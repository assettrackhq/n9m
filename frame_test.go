package n9m_test

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"

	"github.com/assettrackhq/n9m"
)

func TestAppendFrameBytes(t *testing.T) {
	got, err := n9m.AppendFrame(nil, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x08, 0, 0, 0, 0, 0, 0x00, 0x02, 0x52, 0, 0, 0, '{', '}'}
	if !bytes.Equal(got, want) {
		t.Errorf("frame % x, want % x", got, want)
	}
}

func TestAppendFrameKeepsDst(t *testing.T) {
	dst := []byte("before")
	got, err := n9m.AppendFrame(dst, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(got, dst) {
		t.Errorf("frame % x does not start with the existing bytes", got)
	}
}

func TestFrameReader24BitPayloadLength(t *testing.T) {
	payload := bytes.Repeat([]byte{'a'}, 1<<16)
	frame := make([]byte, n9m.HeaderLen, n9m.HeaderLen+len(payload))
	frame[0] = 0x08
	frame[5], frame[6], frame[7] = 0x01, 0x00, 0x00
	frame[8] = 0x52
	frame = append(frame, payload...)

	got, n, err := n9m.ParseFrame(frame)
	if err != nil {
		t.Fatal(err)
	}
	if n != len(frame) || !bytes.Equal(got, payload) {
		t.Errorf("ParseFrame consumed %d of %d and returned %d bytes", n, len(frame), len(got))
	}
	fr := n9m.NewFrameReader(bytes.NewReader(frame))
	got, err = fr.Next()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Errorf("FrameReader returned %d bytes, want %d", len(got), len(payload))
	}
}

func TestFrameReaderRejectsOversizePayload(t *testing.T) {
	header := make([]byte, n9m.HeaderLen)
	header[0] = 0x08
	header[5] = 0xff
	header[8] = 0x52

	if _, _, err := n9m.ParseFrame(header); !errors.Is(err, n9m.ErrFrameTooLarge) {
		t.Errorf("ParseFrame error %v, want %v", err, n9m.ErrFrameTooLarge)
	}
	// Only the header is available: the cap has to reject it before waiting for
	// the payload.
	fr := n9m.NewFrameReader(bytes.NewReader(header))
	if _, err := fr.Next(); !errors.Is(err, n9m.ErrFrameTooLarge) {
		t.Errorf("FrameReader error %v, want %v", err, n9m.ErrFrameTooLarge)
	}
	// The largest accepted length is still read.
	payload := make([]byte, n9m.MaxReadPayload)
	frame := make([]byte, n9m.HeaderLen, n9m.HeaderLen+len(payload))
	frame[0] = 0x08
	frame[5], frame[6], frame[7] = 0x80, 0x00, 0x00 // MaxReadPayload = 8 << 20
	frame[8] = 0x52
	frame = append(frame, payload...)
	if _, n, err := n9m.ParseFrame(frame); err != nil || n != len(frame) {
		t.Errorf("ParseFrame at MaxReadPayload: n %d, error %v", n, err)
	}
}

func TestAppendFrameTooLarge(t *testing.T) {
	_, err := n9m.AppendFrame(nil, make([]byte, n9m.MaxPayload+1))
	if !errors.Is(err, n9m.ErrPayloadTooLarge) {
		t.Errorf("error %v, want %v", err, n9m.ErrPayloadTooLarge)
	}
}

func TestParseFrame(t *testing.T) {
	frame, err := n9m.AppendFrame(nil, []byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	payload, n, err := n9m.ParseFrame(frame)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != `{"a":1}` {
		t.Errorf("payload %q", payload)
	}
	if n != len(frame) {
		t.Errorf("consumed %d, want %d", n, len(frame))
	}
}

func TestParseFrameIgnoresType(t *testing.T) {
	frame, err := n9m.AppendFrame(nil, []byte(`{"TASKID":"1"}`))
	if err != nil {
		t.Fatal(err)
	}
	frame[1], frame[2] = 0x1e, 0x16
	payload, n, err := n9m.ParseFrame(frame)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != `{"TASKID":"1"}` {
		t.Errorf("payload %q", payload)
	}
	if n != len(frame) {
		t.Errorf("consumed %d, want %d", n, len(frame))
	}
}

func TestParseFrameTwoInOneBuffer(t *testing.T) {
	buf, err := n9m.AppendFrame(nil, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	buf, err = n9m.AppendFrame(buf, []byte(`{"b":2}`))
	if err != nil {
		t.Fatal(err)
	}

	first, n, err := n9m.ParseFrame(buf)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != "{}" {
		t.Errorf("first payload %q", first)
	}
	second, _, err := n9m.ParseFrame(buf[n:])
	if err != nil {
		t.Fatal(err)
	}
	if string(second) != `{"b":2}` {
		t.Errorf("second payload %q", second)
	}
}

func TestParseFrameErrors(t *testing.T) {
	whole, err := n9m.AppendFrame(nil, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		buf  []byte
		want error
	}{
		{"empty", nil, n9m.ErrShortFrame},
		{"header only", whole[:n9m.HeaderLen], n9m.ErrShortFrame},
		{"payload cut short", whole[:len(whole)-1], n9m.ErrShortFrame},
		{"wrong first byte", append([]byte{0x09}, whole[1:]...), n9m.ErrHeader},
		{"wrong type byte", append(append([]byte{}, whole[:8]...), append([]byte{0x53}, whole[9:]...)...), n9m.ErrHeader},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := n9m.ParseFrame(tt.buf); !errors.Is(err, tt.want) {
				t.Errorf("error %v, want %v", err, tt.want)
			}
		})
	}
}

// A device's writes have nothing to do with frame boundaries, so the reader has to
// cope with a frame arriving one byte at a time.
func TestFrameReaderDribble(t *testing.T) {
	var buf []byte
	for _, payload := range []string{"{}", `{"second":true}`, `{"third":3}`} {
		var err error
		buf, err = n9m.AppendFrame(buf, []byte(payload))
		if err != nil {
			t.Fatal(err)
		}
	}

	fr := n9m.NewFrameReader(iotest.OneByteReader(bytes.NewReader(buf)))
	for _, want := range []string{"{}", `{"second":true}`, `{"third":3}`} {
		got, err := fr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("payload %q, want %q", got, want)
		}
	}
	if _, err := fr.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("error %v, want EOF", err)
	}
}

func TestFrameReaderTruncated(t *testing.T) {
	frame, err := n9m.AppendFrame(nil, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	fr := n9m.NewFrameReader(bytes.NewReader(frame[:len(frame)-1]))
	if _, err := fr.Next(); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("error %v, want unexpected EOF", err)
	}
}

func TestFrameReaderRejectsGarbage(t *testing.T) {
	fr := n9m.NewFrameReader(bytes.NewReader(make([]byte, 64)))
	if _, err := fr.Next(); !errors.Is(err, n9m.ErrHeader) {
		t.Errorf("error %v, want %v", err, n9m.ErrHeader)
	}
}

func FuzzParseFrame(f *testing.F) {
	frame, err := n9m.AppendFrame(nil, []byte(`{"MODULE":"CERTIFICATE"}`))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(frame)
	f.Add([]byte{0x08, 0, 0, 0, 0, 0, 0xff, 0xff, 0x52, 0, 0, 0})
	f.Fuzz(func(t *testing.T, buf []byte) {
		payload, n, err := n9m.ParseFrame(buf)
		if err != nil {
			return
		}
		if n > len(buf) || len(payload) != n-n9m.HeaderLen {
			t.Fatalf("frame of %d bytes reported %d consumed, %d payload", len(buf), n, len(payload))
		}
	})
}
