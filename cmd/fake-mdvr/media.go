package main

import (
	"log"
	"net"
	"time"

	"github.com/assettrackhq/n9m"
	"github.com/assettrackhq/n9m/annexb"
)

// stream opens the media connection the server asked for and sends Annex-B video down
// it. pictures is how many to send; 0 means live, which runs until the configured time
// is up or the server goes away.
func (d *device) stream(address, name string, kind n9m.StreamKind, pictures int) error {
	conn, err := net.Dial("tcp", address)
	if err != nil {
		return err
	}
	defer conn.Close()
	log.Printf("media connection to %s for %s", address, name)

	hello, err := n9m.AppendFrame(nil, mustJSON(map[string]any{
		"MODULE":    n9m.ModuleCertificate,
		"OPERATION": n9m.OpCreateStream,
		"PARAMETER": map[string]any{"STREAMNAME": name},
		"SESSION":   d.session,
	}))
	if err != nil {
		return err
	}
	if _, err := conn.Write(hello); err != nil {
		return err
	}
	// The server answers the hello with one framed message. Everything after it is raw
	// video, so this is the last frame either side sends on this connection.
	if _, err := n9m.NewFrameReader(conn).Next(); err != nil {
		return err
	}

	interval := time.Duration(float64(time.Second) / fps(d.cfg.fps))
	if kind == n9m.StreamPlayback && d.cfg.playbackSpeed > 1 {
		// Playback runs far faster than real time, which is what the firmware does.
		interval = time.Duration(float64(interval) / d.cfg.playbackSpeed)
	}
	keyEvery := max(int(fps(d.cfg.fps)*2), 1)
	deadline := time.Now().Add(d.cfg.live)

	if _, err := conn.Write(parameterSets()); err != nil {
		return err
	}
	clock := annexb.Clock{FPS: fps(d.cfg.fps)}
	sent := 0
	for n := 0; ; n++ {
		switch {
		case pictures > 0 && n >= pictures:
			log.Printf("%s: sent %d pictures, %s of video", name, sent, clock.Next())
			return nil
		case pictures == 0 && time.Now().After(deadline):
			log.Printf("%s: closing after %d pictures", name, sent)
			return nil
		}
		keyframe := n == 0 || (!d.cfg.oneKeyframe && n%keyEvery == 0)
		if _, err := conn.Write(picture(keyframe, n)); err != nil {
			return err
		}
		clock.Next()
		sent++
		time.Sleep(interval)
	}
}

func fps(v float64) float64 {
	if v <= 0 {
		return annexb.DefaultFPS
	}
	return v
}

// parameterSets returns a sequence parameter set and a picture parameter set. The
// headers are real; a decoder would reject the bodies.
func parameterSets() []byte {
	out := nal(annexb.TypeSPS, 3, 10, 1)
	return append(out, nal(annexb.TypePPS, 3, 3, 2)...)
}

func picture(keyframe bool, n int) []byte {
	if keyframe {
		return nal(annexb.TypeIDR, 3, 24<<10, n)
	}
	return nal(annexb.TypeSlice, 2, 2<<10, n)
}

// nal builds one Annex-B unit: a start code, a header byte, and filler. The filler
// never contains a zero byte, so it cannot accidentally hold a start code and split the
// unit in two.
func nal(nalType uint8, refIdc uint8, size, seed int) []byte {
	out := make([]byte, 0, size+5)
	out = append(out, 0, 0, 0, 1, refIdc<<5|nalType)
	for i := 0; i < size; i++ {
		out = append(out, byte((i+seed)%251)+1)
	}
	return out
}
