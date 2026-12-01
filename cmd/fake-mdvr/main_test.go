package main

import (
	"net"
	"testing"
	"time"

	"github.com/assettrackhq/n9m"
	"github.com/assettrackhq/n9m/annexb"
)

// TestSession runs the simulator against a listener standing in for a server: it has to
// connect, report counting, open a media connection with parameter sets and a keyframe,
// and refuse a second video request while the first one holds the task slot.
func TestSession(t *testing.T) {
	control := listen(t)
	media := listen(t)

	cfg := config{
		server:        control.Addr().String(),
		dsno:          "00E4006A50",
		keepalive:     time.Hour,
		counting:      10 * time.Millisecond,
		live:          5 * time.Second,
		doors:         2,
		channels:      4,
		fps:           25,
		playbackSpeed: 50,
		oneKeyframe:   true,
	}
	d := newDevice(cfg)
	stopped := make(chan error, 1)
	go func() { stopped <- d.run() }()

	nals := make(chan []uint8, 1)
	go serveMedia(t, media, nals)

	conn, err := control.Accept()
	if err != nil {
		t.Fatalf("accepting the device: %v", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	fr := n9m.NewFrameReader(conn)

	hello := next(t, fr)
	if hello.Operation != n9m.OpConnect {
		t.Fatalf("the device opened with %s, want %s", hello.Operation, n9m.OpConnect)
	}
	if dsno, _ := hello.DSNO(); dsno != cfg.dsno {
		t.Fatalf("connected as %q, want %q", dsno, cfg.dsno)
	}
	session := hello.Session
	write(t, conn, n9m.AckConnect(session))

	event := waitFor(t, fr, func(m *n9m.Message) bool { return m.Kind() == n9m.KindCounting })
	counting, err := event.Counting(time.UTC)
	if err != nil {
		t.Fatalf("decoding the counting event: %v", err)
	}
	if counting.CmdNo < 1 || !counting.Valid() {
		t.Fatalf("got %+v, want a numbered event with a position", counting)
	}
	write(t, conn, n9m.AckCounting(session, counting.CmdNo))

	live, err := n9m.RequestLive(n9m.LiveRequest{
		Session:    session,
		Channel:    1,
		IPAndPort:  media.Addr().String(),
		StreamName: n9m.StreamName(n9m.StreamLive, cfg.dsno, 1, "aaaaaa"),
	})
	if err != nil {
		t.Fatal(err)
	}
	write(t, conn, live)

	accepted := waitFor(t, fr, isResult(n9m.OpRequestAliveVideo))
	if res, _ := accepted.Result(); res == nil || !res.OK() {
		t.Fatalf("the device refused the first request: %+v", res)
	}

	select {
	case got := <-nals:
		want := []uint8{annexb.TypeSPS, annexb.TypePPS, annexb.TypeIDR}
		if len(got) != len(want) {
			t.Fatalf("the media connection opened with %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("the media connection opened with %v, want %v", got, want)
			}
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no video arrived on the media connection")
	}

	// The slot is taken until the stream closes, so a second request has to be refused.
	write(t, conn, live)
	refused := waitFor(t, fr, isResult(n9m.OpRequestAliveVideo))
	res, err := refused.Result()
	if err != nil || res == nil {
		t.Fatalf("no answer to the second request: %v", err)
	}
	if res.ErrorCode != n9m.ErrorTaskFull {
		t.Fatalf("the second request answered %d %q, want %d TASK FULL", res.ErrorCode, res.ErrorCause, n9m.ErrorTaskFull)
	}

	conn.Close()
	select {
	case err := <-stopped:
		if err == nil {
			t.Fatal("the device returned without an error after the server went away")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the device kept running after the server went away")
	}
}

// serveMedia accepts the device's media connection, answers the handshake and reports
// the types of the first three units it sends.
func serveMedia(t *testing.T, ln net.Listener, out chan<- []uint8) {
	conn, err := ln.Accept()
	if err != nil {
		t.Errorf("accepting the media connection: %v", err)
		return
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Error(err)
		return
	}

	fr := n9m.NewFrameReader(conn)
	payload, err := fr.Next()
	if err != nil {
		t.Errorf("reading the media handshake: %v", err)
		return
	}
	m, err := n9m.Parse(payload)
	if err != nil || m.Operation != n9m.OpCreateStream {
		t.Errorf("the media connection opened with %q, want %s", payload, n9m.OpCreateStream)
		return
	}
	name, err := n9m.ParseCreateStream(m)
	if err != nil {
		t.Errorf("the handshake carried no stream name: %v", err)
		return
	}
	frame, err := n9m.AppendFrame(nil, n9m.AckCreateStream(m.Session, name))
	if err != nil {
		t.Error(err)
		return
	}
	if _, err := conn.Write(frame); err != nil {
		t.Errorf("answering the handshake: %v", err)
		return
	}

	var s annexb.Splitter
	var types []uint8
	buf := make([]byte, 4096)
	for len(types) < 3 {
		n, err := conn.Read(buf)
		if n > 0 {
			if _, err := s.Write(buf[:n]); err != nil {
				t.Errorf("splitting the video: %v", err)
				return
			}
			for len(types) < 3 {
				nal, ok := s.Next()
				if !ok {
					break
				}
				if typ, ok := annexb.Type(nal); ok {
					types = append(types, typ)
				}
			}
		}
		if err != nil {
			t.Errorf("reading the video: %v", err)
			return
		}
	}
	out <- types

	// Keep reading so the device's writes do not block while the test finishes.
	for {
		if _, err := conn.Read(buf); err != nil {
			return
		}
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln
}

func write(t *testing.T, conn net.Conn, payload []byte) {
	t.Helper()
	frame, err := n9m.AppendFrame(nil, payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(frame); err != nil {
		t.Fatalf("writing to the device: %v", err)
	}
}

func next(t *testing.T, fr *n9m.FrameReader) *n9m.Message {
	t.Helper()
	for {
		payload, err := fr.Next()
		if err != nil {
			t.Fatalf("reading from the device: %v", err)
		}
		m, err := n9m.Parse(payload)
		if err == nil {
			return m
		}
	}
}

func waitFor(t *testing.T, fr *n9m.FrameReader, match func(*n9m.Message) bool) *n9m.Message {
	t.Helper()
	for i := 0; i < 100; i++ {
		if m := next(t, fr); match(m) {
			return m
		}
	}
	t.Fatal("the device never sent the message the test was waiting for")
	return nil
}

func isResult(operation string) func(*n9m.Message) bool {
	return func(m *n9m.Message) bool {
		if m.Operation != operation {
			return false
		}
		res, err := m.Result()
		return err == nil && res != nil
	}
}
