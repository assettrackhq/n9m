package n9m_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"
	"testing/iotest"

	"github.com/assettrackhq/n9m"
	"github.com/assettrackhq/n9m/annexb"
)

const mediaMetadataLen = 300

type accessUnit struct {
	annexB []byte
	key    bool
}

// syntheticAccessUnits splits the generated clip into the pictures the way the raw
// media channel carries them: each picture with the non-picture NAL units that
// precede it.
func syntheticAccessUnits(t *testing.T) []accessUnit {
	t.Helper()
	stream, err := os.ReadFile("testdata/media/testsrc.h264")
	if err != nil {
		t.Fatal(err)
	}

	var s annexb.Splitter
	if _, err := s.Write(stream); err != nil {
		t.Fatal(err)
	}
	var units []accessUnit
	var current []byte
	var key bool
	for {
		unit, ok := s.Next()
		if !ok {
			unit, ok = s.Flush()
			if !ok {
				break
			}
		}
		typ, ok := annexb.Type(unit)
		if !ok {
			t.Fatalf("unit % x does not start with a start code", unit)
		}
		current = append(current, unit...)
		if annexb.IsKeyframe(typ) {
			key = true
		}
		if annexb.IsPicture(typ) {
			units = append(units, accessUnit{annexB: current, key: key})
			current = nil
			key = false
		}
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	if len(current) != 0 {
		t.Fatalf("%d trailing non-picture bytes", len(current))
	}
	return units
}

func mediaTag(key bool) []byte {
	return mediaTagFor(0, mediaTagKind(key))
}

func mediaTagFor(camera byte, kind byte) []byte {
	return []byte{camera, kind, 'd', 'c'}
}

func mediaTagKind(key bool) byte {
	if key {
		return '2'
	}
	return '3'
}

func mediaPayload(tag []byte, n int, metadata, annex []byte) []byte {
	payload := make([]byte, 0, 7+len(metadata)+len(annex))
	payload = append(payload, tag...)
	payload = append(payload, byte(n), byte(n>>8), byte(n>>16))
	payload = append(payload, metadata...)
	return append(payload, annex...)
}

func framedMediaFrame(t *testing.T, payload []byte) []byte {
	t.Helper()
	frame, err := n9m.AppendFrame(nil, payload)
	if err != nil {
		t.Fatal(err)
	}
	frame[1], frame[2] = 0x02, 0x00
	return frame
}

func framedMediaFrameCamera(t *testing.T, camera byte, payload []byte) []byte {
	t.Helper()
	frame := framedMediaFrame(t, payload)
	frame[1], frame[2] = 0x02, camera
	return frame
}

func framedPlaybackMediaFrameCamera(t *testing.T, camera byte, payload []byte) []byte {
	t.Helper()
	frame := framedMediaFrame(t, payload)
	frame[1], frame[2] = 0x04, camera
	return frame
}

func mediaFrame(t *testing.T, au []byte, key bool, metadata []byte) []byte {
	t.Helper()
	return framedMediaFrame(t, mediaPayload(mediaTag(key), len(au), metadata, au))
}

func TestMediaReaderFramedRoundTrip(t *testing.T) {
	if got := n9m.FrameTypeMedia.String(); got != "media" {
		t.Errorf("type name %q, want media", got)
	}
	units := syntheticAccessUnits(t)
	if len(units) != 20 {
		t.Fatalf("generated clip has %d pictures, want 20", len(units))
	}
	var keyAt []int
	for i, u := range units {
		if u.key {
			keyAt = append(keyAt, i)
		}
	}
	if len(keyAt) != 2 || keyAt[0] != 0 || keyAt[1] != 15 {
		t.Fatalf("key pictures at %v, want [0 15]", keyAt)
	}

	metadata := make([]byte, mediaMetadataLen)
	var stream []byte
	for _, u := range units {
		stream = append(stream, mediaFrame(t, u.annexB, u.key, metadata)...)
	}

	mr := n9m.NewMediaReader(bytes.NewReader(stream))
	for i, want := range units {
		got, err := mr.Next()
		if err != nil {
			t.Fatalf("picture %d: %v", i, err)
		}
		if got.Key != want.key {
			t.Errorf("picture %d: key %v, want %v", i, got.Key, want.key)
		}
		if !bytes.Equal(got.AnnexB, want.annexB) {
			t.Errorf("picture %d: %d bytes, want %d", i, len(got.AnnexB), len(want.annexB))
		}
	}
	if _, err := mr.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("error %v, want EOF", err)
	}
	if got := mr.Skipped(); got != 0 {
		t.Errorf("skipped %d frames, want 0", got)
	}
}

func TestMediaReaderFramedDribble(t *testing.T) {
	units := syntheticAccessUnits(t)
	metadata := make([]byte, mediaMetadataLen)
	var stream []byte
	for _, u := range units[:3] {
		stream = append(stream, mediaFrame(t, u.annexB, u.key, metadata)...)
	}

	mr := n9m.NewMediaReader(iotest.OneByteReader(bytes.NewReader(stream)))
	for i, want := range units[:3] {
		got, err := mr.Next()
		if err != nil {
			t.Fatalf("picture %d: %v", i, err)
		}
		if got.Key != want.key || !bytes.Equal(got.AnnexB, want.annexB) {
			t.Errorf("picture %d: key %v, %d bytes", i, got.Key, len(got.AnnexB))
		}
	}
	if _, err := mr.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("error %v, want EOF", err)
	}
}

func TestMediaReaderSkipsOtherTypes(t *testing.T) {
	units := syntheticAccessUnits(t)
	metadata := make([]byte, mediaMetadataLen)
	other, err := n9m.AppendFrame(nil, []byte(`{"TASKID":"1"}`))
	if err != nil {
		t.Fatal(err)
	}
	binary := append([]byte{}, other...)
	binary[1], binary[2] = 0x16, 0x02

	var stream []byte
	stream = append(stream, other...)
	stream = append(stream, mediaFrame(t, units[0].annexB, units[0].key, metadata)...)
	stream = append(stream, other...)
	stream = append(stream, binary...)
	stream = append(stream, mediaFrame(t, units[1].annexB, units[1].key, metadata)...)

	mr := n9m.NewMediaReader(bytes.NewReader(stream))
	first, err := mr.Next()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.AnnexB, units[0].annexB) || !first.Key {
		t.Errorf("first picture: key %v, %d bytes", first.Key, len(first.AnnexB))
	}
	if got := mr.Skipped(); got != 1 {
		t.Errorf("skipped %d frames before the first picture, want 1", got)
	}
	second, err := mr.Next()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(second.AnnexB, units[1].annexB) || second.Key {
		t.Errorf("second picture: key %v, %d bytes", second.Key, len(second.AnnexB))
	}
	if got := mr.Skipped(); got != 3 {
		t.Errorf("skipped %d frames in total, want 3", got)
	}
	if _, err := mr.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("error %v, want EOF", err)
	}
}

func TestMediaReaderRawRoundTrip(t *testing.T) {
	units := syntheticAccessUnits(t)
	if len(units) != 20 {
		t.Fatalf("fixture has %d pictures, want 20", len(units))
	}
	stream, err := os.ReadFile("testdata/media/testsrc.h264")
	if err != nil {
		t.Fatal(err)
	}

	mr := n9m.NewMediaReader(iotest.OneByteReader(bytes.NewReader(stream)))
	for i, want := range units {
		got, err := mr.Next()
		if err != nil {
			t.Fatalf("picture %d: %v", i, err)
		}
		if got.Key != want.key {
			t.Errorf("picture %d: key %v, want %v", i, got.Key, want.key)
		}
		if !bytes.Equal(got.AnnexB, want.annexB) {
			t.Errorf("picture %d: %d bytes, want %d", i, len(got.AnnexB), len(want.annexB))
		}
	}
	if _, err := mr.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("error %v, want EOF", err)
	}
	if got := mr.Skipped(); got != 0 {
		t.Errorf("skipped %d frames, want 0", got)
	}
}

func TestMediaReaderRawReadError(t *testing.T) {
	errRead := errors.New("read failed")
	stream := []byte{
		0x00, 0x00, 0x01, 0x65, 0x88,
		0x00, 0x00, 0x01, 0x41, 0x9a,
	}
	r := io.MultiReader(bytes.NewReader(stream), iotest.ErrReader(errRead))
	mr := n9m.NewMediaReader(r)
	first, err := mr.Next()
	if err != nil {
		t.Fatal(err)
	}
	if !first.Key || !bytes.Equal(first.AnnexB, stream[:5]) {
		t.Errorf("first picture: key %v, % x", first.Key, first.AnnexB)
	}
	if _, err := mr.Next(); !errors.Is(err, errRead) {
		t.Errorf("error %v, want %v", err, errRead)
	}
}

func TestMediaReaderRawShortStartCode(t *testing.T) {
	stream := []byte{
		0x00, 0x00, 0x01, 0x65, 0x88,
		0x00, 0x00, 0x01, 0x41, 0x9a,
		0x00, 0x00, 0x01,
	}
	mr := n9m.NewMediaReader(bytes.NewReader(stream))
	first, err := mr.Next()
	if err != nil {
		t.Fatal(err)
	}
	if !first.Key || !bytes.Equal(first.AnnexB, stream[:5]) {
		t.Errorf("first picture: key %v, % x", first.Key, first.AnnexB)
	}
	second, err := mr.Next()
	if err != nil {
		t.Fatal(err)
	}
	if second.Key || !bytes.Equal(second.AnnexB, stream[5:10]) {
		t.Errorf("second picture: key %v, % x", second.Key, second.AnnexB)
	}
	if _, err := mr.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("error %v, want EOF", err)
	}
}

func TestMediaReaderRejectsMalformed(t *testing.T) {
	units := syntheticAccessUnits(t)
	au := units[0].annexB
	good := mediaFrame(t, au, true, make([]byte, mediaMetadataLen))

	tests := []struct {
		name   string
		stream []byte
		want   error
	}{
		{"empty", nil, io.EOF},
		{"truncated header", good[:n9m.HeaderLen-1], io.ErrUnexpectedEOF},
		{"truncated payload", good[:len(good)-1], io.ErrUnexpectedEOF},
		{"bad header marker", append(append([]byte{}, good[:8]...), append([]byte{0x53}, good[9:]...)...), n9m.ErrHeader},
		{"not a media stream", bytes.Repeat([]byte{0xde}, 16), n9m.ErrMediaHeader},
		{"payload shorter than sub-header", framedMediaFrame(t, []byte{0x00, '2', 'd', 'c'}), n9m.ErrMediaLength},
		{"zero length", framedMediaFrame(t, mediaPayload(mediaTag(true), 0, nil, nil)), n9m.ErrMediaLength},
		{"length larger than payload", framedMediaFrame(t, mediaPayload(mediaTag(true), len(au)+1, nil, au)), n9m.ErrMediaLength},
		{"wrong tag", framedMediaFrame(t, mediaPayload([]byte{0x00, '2', 'd', 'x'}, len(au), nil, au)), n9m.ErrMediaTag},
		{"camera index out of range", framedMediaFrame(t, mediaPayload([]byte{0x20, '2', 'd', 'c'}, len(au), nil, au)), n9m.ErrMediaTag},
		{"not a start code", framedMediaFrame(t, mediaPayload(mediaTag(false), 4, nil, []byte("nope"))), n9m.ErrMediaAnnexB},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mr := n9m.NewMediaReader(bytes.NewReader(tt.stream))
			_, err := mr.Next()
			if !errors.Is(err, tt.want) {
				t.Errorf("error %v, want %v", err, tt.want)
			}
		})
	}
}

func TestMediaReaderCameraChannelsAndFourDC(t *testing.T) {
	units := syntheticAccessUnits(t)
	metadata := make([]byte, mediaMetadataLen)
	nonPicture := mediaPayload(mediaTagFor(1, '4'), 8, make([]byte, 40), []byte("ignored!"))
	var stream []byte
	stream = append(stream, framedMediaFrameCamera(t, 0, mediaPayload(mediaTagFor(0, '2'), len(units[0].annexB), metadata, units[0].annexB))...)
	stream = append(stream, framedMediaFrameCamera(t, 1, nonPicture)...)
	stream = append(stream, framedMediaFrameCamera(t, 1, mediaPayload(mediaTagFor(1, '3'), len(units[1].annexB), metadata, units[1].annexB))...)
	stream = append(stream, framedMediaFrameCamera(t, 1, mediaPayload(mediaTagFor(1, '2'), len(units[2].annexB), metadata, units[2].annexB))...)
	stream = append(stream, framedMediaFrameCamera(t, 0, mediaPayload(mediaTagFor(0, '4'), 0, nil, nil))...)

	mr := n9m.NewMediaReader(bytes.NewReader(stream))
	want := []struct {
		channel int
		key     bool
		annex   []byte
	}{
		{1, true, units[0].annexB},
		{2, false, units[1].annexB},
		{2, true, units[2].annexB},
	}
	for i, w := range want {
		pic, err := mr.Next()
		if err != nil {
			t.Fatalf("picture %d: %v", i, err)
		}
		if pic.Channel != w.channel || pic.Key != w.key || !bytes.Equal(pic.AnnexB, w.annex) {
			t.Errorf("picture %d: channel %d key %v, want channel %d key %v", i, pic.Channel, pic.Key, w.channel, w.key)
		}
	}
	if _, err := mr.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("error %v, want EOF", err)
	}
	if got := mr.Skipped(); got != 2 {
		t.Errorf("skipped %d frames, want 2", got)
	}
}

func TestMediaReaderCameraThirtyTwo(t *testing.T) {
	units := syntheticAccessUnits(t)
	payload := mediaPayload(mediaTagFor(31, '2'), len(units[0].annexB), nil, units[0].annexB)
	mr := n9m.NewMediaReader(bytes.NewReader(framedMediaFrameCamera(t, 31, payload)))
	pic, err := mr.Next()
	if err != nil {
		t.Fatal(err)
	}
	if pic.Channel != 32 || !pic.Key {
		t.Errorf("picture channel %d key %v, want channel 32 key true", pic.Channel, pic.Key)
	}
}

func TestMediaReaderPlaybackFrameTypes(t *testing.T) {
	units := syntheticAccessUnits(t)
	metadata := make([]byte, mediaMetadataLen)
	var stream []byte
	stream = append(stream, framedPlaybackMediaFrameCamera(t, 0, mediaPayload(mediaTagFor(0, '2'), len(units[0].annexB), metadata, units[0].annexB))...)
	stream = append(stream, framedPlaybackMediaFrameCamera(t, 1, mediaPayload(mediaTagFor(1, '3'), len(units[1].annexB), metadata, units[1].annexB))...)
	stream = append(stream, framedPlaybackMediaFrameCamera(t, 31, mediaPayload(mediaTagFor(31, '2'), len(units[2].annexB), metadata, units[2].annexB))...)
	stream = append(stream, framedMediaFrameCamera(t, 2, mediaPayload(mediaTagFor(2, '3'), len(units[3].annexB), metadata, units[3].annexB))...)

	mr := n9m.NewMediaReader(bytes.NewReader(stream))
	want := []struct {
		channel int
		key     bool
		annex   []byte
	}{
		{1, true, units[0].annexB},
		{2, false, units[1].annexB},
		{32, true, units[2].annexB},
		{3, false, units[3].annexB},
	}
	for i, w := range want {
		pic, err := mr.Next()
		if err != nil {
			t.Fatalf("picture %d: %v", i, err)
		}
		if pic.Channel != w.channel || pic.Key != w.key || !bytes.Equal(pic.AnnexB, w.annex) {
			t.Errorf("picture %d: channel %d key %v, want channel %d key %v", i, pic.Channel, pic.Key, w.channel, w.key)
		}
	}
	if _, err := mr.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("error %v, want EOF", err)
	}
	if got := mr.Skipped(); got != 0 {
		t.Errorf("skipped %d frames, want 0", got)
	}
	if got := n9m.FrameTypePlaybackMedia.String(); got != "playback media" {
		t.Errorf("playback type name %q, want playback media", got)
	}
}
