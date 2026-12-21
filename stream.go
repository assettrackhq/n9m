package n9m

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
)

// A StreamKind is the first field of a stream name. The firmware routes on it: live
// view and playback are different numbers and are not interchangeable.
type StreamKind int

// The stream kinds observed in captures.
const (
	StreamLive     StreamKind = 1
	StreamPlayback StreamKind = 7
)

const suffixAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// RandomSuffix returns six characters to make a stream name unique. A name reused
// while the device still has the old stream open is one of the ways the media task
// slot gets stuck.
func RandomSuffix() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		panic("n9m: crypto/rand: " + err.Error())
	}
	for i := range b {
		b[i] = suffixAlphabet[int(b[i])%len(suffixAlphabet)]
	}
	return string(b)
}

// StreamName builds the name that ties a video command to the media connection the
// device opens for it: kind, serial, channel and a suffix, joined by underscores.
// Pass RandomSuffix for the suffix; tests pass a fixed one.
func StreamName(kind StreamKind, dsno string, channel int, suffix string) string {
	return fmt.Sprintf("%d_%s_%d_%s", kind, dsno, channel, suffix)
}

// ParseCreateStream reads the handshake that opens a media connection and returns the
// stream name, which is how the connection is matched to the command that asked for
// it. The name is at most MaxStreamNameLen characters of visible ASCII, or it is an
// error. Answer it with AckCreateStream; what the device sends afterwards is read with
// MediaReader: raw Annex-B on the earlier model, or 12-byte frames whose media type
// carries the camera index, with a 4dc/further tag byte on the payload.
// on an AD Plus 2.0.
func ParseCreateStream(m *Message) (streamName string, err error) {
	if m.Kind() != KindCreateStream {
		return "", fmt.Errorf("n9m: %s is not a media handshake", m.Kind())
	}
	var p struct {
		StreamName string `json:"STREAMNAME"`
	}
	if err := json.Unmarshal(m.Parameter, &p); err != nil {
		return "", fmt.Errorf("n9m: decode handshake: %w", err)
	}
	if p.StreamName == "" {
		return "", errors.New("n9m: handshake has no STREAMNAME")
	}
	if !printable(p.StreamName, MaxStreamNameLen) {
		return "", fmt.Errorf("n9m: STREAMNAME is not 1..%d characters of visible ASCII (%d bytes)", MaxStreamNameLen, len(p.StreamName))
	}
	return p.StreamName, nil
}
