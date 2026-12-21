package annexb_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/assettrackhq/n9m/annexb"
)

func nal(startCode []byte, header byte, body ...byte) []byte {
	return append(append(append([]byte{}, startCode...), header), body...)
}

var (
	short = []byte{0x00, 0x00, 0x01}
	long  = []byte{0x00, 0x00, 0x00, 0x01}
)

// What a media session looks like: parameter sets, one keyframe, then slices.
func TestSplitterStream(t *testing.T) {
	stream := append([]byte{},
		nal(long, 0x67, 0x42, 0x00, 0x1e)...) // SPS
	stream = append(stream, nal(long, 0x68, 0xce, 0x3c, 0x80)...)
	stream = append(stream, nal(long, 0x65, 0x88, 0x84)...)
	stream = append(stream, nal(short, 0x41, 0x9a)...)
	stream = append(stream, nal(short, 0x41, 0x9b)...)

	// One more start code so the last slice is complete.
	stream = append(stream, short...)

	var s annexb.Splitter
	var types []uint8
	for i := 0; i < len(stream); i += 7 { // chunks that straddle start codes
		end := min(i+7, len(stream))
		if _, err := s.Write(stream[i:end]); err != nil {
			t.Fatal(err)
		}
		for {
			unit, ok := s.Next()
			if !ok {
				break
			}
			typ, ok := annexb.Type(unit)
			if !ok {
				t.Fatalf("unit % x does not start with a start code", unit)
			}
			types = append(types, typ)
		}
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}

	want := []uint8{annexb.TypeSPS, annexb.TypePPS, annexb.TypeIDR, annexb.TypeSlice, annexb.TypeSlice}
	if len(types) != len(want) {
		t.Fatalf("types %v, want %v", types, want)
	}
	for i := range want {
		if types[i] != want[i] {
			t.Errorf("unit %d is type %d, want %d", i, types[i], want[i])
		}
	}

	var pictures int
	for _, typ := range types {
		if annexb.IsPicture(typ) {
			pictures++
		}
	}
	if pictures != 3 {
		t.Errorf("counted %d pictures, want 3", pictures)
	}
}

// A unit is only whole once the next start code arrives, so the last one of a session
// stays in the buffer.
func TestSplitterHoldsLastUnit(t *testing.T) {
	var s annexb.Splitter
	if _, err := s.Write(nal(long, 0x65, 0x01, 0x02)); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Next(); ok {
		t.Error("a unit with no start code after it was handed out")
	}
	if s.Buffered() == 0 {
		t.Error("the incomplete unit was dropped")
	}
}

// Anything can reach the media port, so a stream that never sends a second start code
// must not grow the buffer without bound.
func TestSplitterLimit(t *testing.T) {
	s := annexb.Splitter{Limit: 64}
	if _, err := s.Write(nal(long, 0x65)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write(make([]byte, 64)); !errors.Is(err, annexb.ErrTooLarge) {
		t.Fatalf("error %v, want %v", err, annexb.ErrTooLarge)
	}
	if _, ok := s.Next(); ok {
		t.Error("the splitter kept going after the limit")
	}
	if !errors.Is(s.Err(), annexb.ErrTooLarge) {
		t.Errorf("Err is %v", s.Err())
	}
}

// Bytes before the first start code are not part of any unit.
func TestSplitterSkipsLeadingGarbage(t *testing.T) {
	var s annexb.Splitter
	stream := append([]byte{0xde, 0xad, 0xbe, 0xef}, nal(short, 0x65, 0x01)...)
	stream = append(stream, short...)
	if _, err := s.Write(stream); err != nil {
		t.Fatal(err)
	}
	unit, ok := s.Next()
	if !ok {
		t.Fatal("no unit")
	}
	typ, _ := annexb.Type(unit)
	if typ != annexb.TypeIDR {
		t.Errorf("type %d, want %d", typ, annexb.TypeIDR)
	}
}

// A start code split across two writes still has to be found.
func TestSplitterStartCodeAcrossWrites(t *testing.T) {
	var s annexb.Splitter
	var found bool
	for _, chunk := range [][]byte{
		{0x00, 0x00},
		{0x01, 0x65, 0x01},
		{0x00, 0x00},
		{0x01},
	} {
		if _, err := s.Write(chunk); err != nil {
			t.Fatal(err)
		}
		for {
			unit, ok := s.Next()
			if !ok {
				break
			}
			if typ, _ := annexb.Type(unit); typ == annexb.TypeIDR {
				found = true
			}
		}
	}
	if !found {
		t.Error("the keyframe was lost at a chunk boundary")
	}
}

// A unit that arrives in small chunks must cost one pass over its bytes, not one pass
// per chunk. Rescanning from the start of the unit took minutes on this input.
func TestSplitterLinearOnOneLongUnit(t *testing.T) {
	const chunk = 16
	body := make([]byte, annexb.DefaultLimit-2*len(short)-1)
	for i := range body {
		body[i] = 0xaa
	}
	stream := nal(short, 0x65, body...)

	var s annexb.Splitter
	begin := time.Now()
	for off := 0; off < len(stream); off += chunk {
		if _, err := s.Write(stream[off:min(off+chunk, len(stream))]); err != nil {
			t.Fatal(err)
		}
		if unit, ok := s.Next(); ok {
			t.Fatalf("unit of %d bytes returned before its end", len(unit))
		}
	}
	if took := time.Since(begin); took > time.Second {
		t.Errorf("%d bytes in %d-byte chunks took %s", len(stream), chunk, took)
	}

	if _, err := s.Write(short); err != nil {
		t.Fatal(err)
	}
	unit, ok := s.Next()
	if !ok || len(unit) != len(stream) {
		t.Errorf("got %d bytes, ok %v, want the whole %d-byte unit", len(unit), ok, len(stream))
	}
}

// Without any start code nothing is worth keeping, and nothing may take long.
func TestSplitterLinearWithoutStartCode(t *testing.T) {
	var s annexb.Splitter
	chunk := make([]byte, 64)
	for i := range chunk {
		chunk[i] = 0xaa
	}
	begin := time.Now()
	for i := 0; i < annexb.DefaultLimit/len(chunk); i++ {
		if _, err := s.Write(chunk); err != nil {
			t.Fatal(err)
		}
		if _, ok := s.Next(); ok {
			t.Fatal("a unit came out of bytes with no start code")
		}
	}
	if took := time.Since(begin); took > 2*time.Second {
		t.Errorf("4 MB without a start code took %s", took)
	}
	if s.Buffered() > 2 {
		t.Errorf("%d bytes kept with no start code in sight", s.Buffered())
	}
}

// Splitting must not depend on where the chunks end, so the cached scan position
// cannot hide a start code.
func TestSplitterSameUnitsForEveryChunking(t *testing.T) {
	stream := append([]byte{0xde, 0xad}, nal(long, 0x67, 0x00, 0x00, 0x02)...)
	stream = append(stream, nal(short, 0x65, 0x00, 0x01, 0x00, 0x00)...)
	stream = append(stream, nal(short, 0x41, 0x9a)...)
	stream = append(stream, long...)

	units := func(chunk int) [][]byte {
		var s annexb.Splitter
		var out [][]byte
		for off := 0; off < len(stream); off += chunk {
			if _, err := s.Write(stream[off:min(off+chunk, len(stream))]); err != nil {
				t.Fatal(err)
			}
			for {
				unit, ok := s.Next()
				if !ok {
					break
				}
				out = append(out, append([]byte{}, unit...))
			}
		}
		return out
	}
	want := units(len(stream))
	if len(want) != 3 {
		t.Fatalf("whole stream split into %d units, want 3", len(want))
	}
	for chunk := 1; chunk < len(stream); chunk++ {
		got := units(chunk)
		if len(got) != len(want) {
			t.Fatalf("%d-byte chunks gave %d units, want %d", chunk, len(got), len(want))
		}
		for i := range want {
			if !bytes.Equal(got[i], want[i]) {
				t.Errorf("%d-byte chunks: unit %d is % x, want % x", chunk, i, got[i], want[i])
			}
		}
	}
}

func TestType(t *testing.T) {
	if _, ok := annexb.Type([]byte{0x00, 0x00, 0x01}); ok {
		t.Error("a start code with no header byte was accepted")
	}
	if _, ok := annexb.Type(nil); ok {
		t.Error("an empty unit was accepted")
	}
	if typ, ok := annexb.Type(nal(long, 0x65)); !ok || typ != annexb.TypeIDR {
		t.Errorf("four-byte start code gave type %d, ok %v", typ, ok)
	}
	if !annexb.IsKeyframe(annexb.TypeIDR) || annexb.IsKeyframe(annexb.TypeSlice) {
		t.Error("keyframe test is wrong")
	}
	for typ := uint8(16); typ <= 21; typ++ {
		if !annexb.IsKeyframe(typ) || !annexb.IsPictureH265(typ) {
			t.Errorf("H.265 IRAP type %d not reported as key picture", typ)
		}
	}
	if annexb.IsKeyframe(22) || annexb.IsPictureH265(32) {
		t.Error("non-picture H.265 unit counted as an IRAP picture")
	}
	if typ, ok := annexb.TypeH265([]byte{0x00, 0x00, 0x01, 0x26, 0x01}); !ok || typ != 19 {
		t.Errorf("H.265 IDR gave type %d, ok %v", typ, ok)
	}
	if annexb.IsPicture(annexb.TypeSPS) || annexb.IsPicture(annexb.TypePPS) {
		t.Error("parameter sets counted as pictures")
	}
}

// The media channel carries no timestamps at all, so the clock is all a player gets.
func TestClock(t *testing.T) {
	c := annexb.Clock{FPS: 25}
	for i, want := range []time.Duration{0, 40 * time.Millisecond, 80 * time.Millisecond} {
		if got := c.Next(); got != want {
			t.Errorf("picture %d at %s, want %s", i, got, want)
		}
	}
	if c.Pictures() != 3 {
		t.Errorf("counted %d pictures", c.Pictures())
	}
}

func TestClockDefaultFPS(t *testing.T) {
	var c annexb.Clock
	c.Next()
	fps := annexb.DefaultFPS
	want := time.Duration(float64(time.Second) / fps)
	if got := c.Next(); got != want {
		t.Errorf("second picture at %s, want %s", got, want)
	}
}

func FuzzSplitter(f *testing.F) {
	f.Add(append(nal(long, 0x65, 0x01), short...))
	f.Add([]byte{0x00, 0x00, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x01})
	f.Fuzz(func(t *testing.T, stream []byte) {
		var s annexb.Splitter
		if _, err := s.Write(stream); err != nil {
			return
		}
		for {
			unit, ok := s.Next()
			if !ok {
				return
			}
			if len(unit) < len(short) {
				t.Fatalf("unit % x is shorter than a start code", unit)
			}
			annexb.Type(unit)
		}
	})
}
