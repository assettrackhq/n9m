package n9m_test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/assettrackhq/n9m"
)

func binaryPosition(lon, lat, speed, heading, altitude uint32, flag byte, clock string) []byte {
	b := make([]byte, n9m.BinaryPayloadLen)
	b[2] = flag
	binary.BigEndian.PutUint32(b[4:8], lon)
	binary.BigEndian.PutUint32(b[8:12], lat)
	binary.BigEndian.PutUint32(b[12:16], speed)
	binary.BigEndian.PutUint32(b[16:20], heading)
	binary.BigEndian.PutUint32(b[20:24], altitude)
	copy(b[24:38], clock)
	return b
}

// The three AD Plus 2.0 samples sit at the same sanitized position with the time moving
// 30 seconds and the flag changing once.
func TestBinaryPositionSamples(t *testing.T) {
	raw, err := os.ReadFile("testdata/adplus2/position-binary.hex")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("%d samples, want 3", len(lines))
	}
	wantFlag := []byte{1, 1, 0}
	wantClock := []string{"20261219173349", "20261219173419", "20261219173449"}
	zone := time.FixedZone("UTC+8", 8*3600)

	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			t.Fatalf("sample %d: %q", i, line)
		}
		header, err := hex.DecodeString(fields[0])
		if err != nil {
			t.Fatal(err)
		}
		payload, err := hex.DecodeString(fields[1])
		if err != nil {
			t.Fatal(err)
		}
		if len(header) != n9m.HeaderLen {
			t.Fatalf("sample %d: header %d bytes", i, len(header))
		}
		if len(payload) != n9m.BinaryPayloadLen {
			t.Fatalf("sample %d: payload %d bytes", i, len(payload))
		}

		// The frame reader has to accept the header and expose its type.
		fr := n9m.NewFrameReader(bytes.NewReader(append(append([]byte{}, header...), payload...)))
		gotPayload, err := fr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(gotPayload, payload) {
			t.Errorf("sample %d: payload % x", i, gotPayload)
		}
		if !bytes.Equal(fr.Header(), header) {
			t.Errorf("sample %d: header % x, want % x", i, fr.Header(), header)
		}
		if got := fr.Type(); got != n9m.FrameTypeBinary {
			t.Errorf("sample %d: type %s, want binary", i, got)
		}
		if _, err := fr.Next(); !errors.Is(err, io.EOF) {
			t.Errorf("sample %d: error %v, want EOF", i, err)
		}

		p, err := n9m.DecodeBinaryPosition(payload, zone)
		if err != nil {
			t.Fatal(err)
		}
		if p.Latitude != -33.868820 || p.Longitude != 151.209290 {
			t.Errorf("sample %d: position %f, %f", i, p.Latitude, p.Longitude)
		}
		if p.Heading != 9940 {
			t.Errorf("sample %d: heading %d", i, p.Heading)
		}
		if p.Altitude != 1209 {
			t.Errorf("sample %d: altitude %d", i, p.Altitude)
		}
		if p.Speed != 0 {
			t.Errorf("sample %d: speed %d", i, p.Speed)
		}
		if p.Flag != wantFlag[i] {
			t.Errorf("sample %d: flag %d, want %d", i, p.Flag, wantFlag[i])
		}
		wantTime, err := time.ParseInLocation(n9m.TimeLayout, wantClock[i], zone)
		if err != nil {
			t.Fatal(err)
		}
		if !p.Time.Equal(wantTime) {
			t.Errorf("sample %d: time %s, want %s", i, p.Time, wantTime)
		}
	}
}

func TestFrameReaderTypes(t *testing.T) {
	jsonFrame, err := n9m.AppendFrame(nil, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	telemetry := append([]byte{}, jsonFrame...)
	telemetry[1], telemetry[2] = 0x1e, 0x16
	binaryFrame := append([]byte{}, jsonFrame...)
	binaryFrame[1], binaryFrame[2] = 0x16, 0x02

	fr := n9m.NewFrameReader(bytes.NewReader(append(append(append([]byte{}, jsonFrame...), telemetry...), binaryFrame...)))
	for _, tt := range []struct {
		want     n9m.FrameType
		wantName string
	}{
		{n9m.FrameTypeJSON, "json"},
		{n9m.FrameTypeTelemetry, "telemetry"},
		{n9m.FrameTypeBinary, "binary"},
	} {
		if _, err := fr.Next(); err != nil {
			t.Fatal(err)
		}
		if got := fr.Type(); got != tt.want {
			t.Errorf("type %v, want %v", got, tt.want)
		}
		if got := fr.Type().String(); got != tt.wantName {
			t.Errorf("type name %q, want %q", got, tt.wantName)
		}
	}
	if got := n9m.FrameType(0xffff).String(); got == "" {
		t.Error("unknown frame type has no name")
	}
}

func TestDecodeBinaryPositionSignAndLimits(t *testing.T) {
	const sign = uint32(1) << 31
	for _, tt := range []struct {
		name     string
		lon, lat uint32
		wantLon  float64
		wantLat  float64
	}{
		{"north east", 180_000_000, 90_000_000, 180, 90},
		{"south west", sign | 180_000_000, sign | 90_000_000, -180, -90},
		{"zero", 0, 0, 0, 0},
		{"negative zero", sign, sign, 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := n9m.DecodeBinaryPosition(binaryPosition(tt.lon, tt.lat, 7, 8, 9, 1, "20261219173349"), time.UTC)
			if err != nil {
				t.Fatal(err)
			}
			if p.Longitude != tt.wantLon || p.Latitude != tt.wantLat {
				t.Errorf("position %f, %f, want %f, %f", p.Latitude, p.Longitude, tt.wantLat, tt.wantLon)
			}
			if p.Speed != 7 || p.Heading != 8 || p.Altitude != 9 {
				t.Errorf("speed %d heading %d altitude %d", p.Speed, p.Heading, p.Altitude)
			}
		})
	}
}

func TestDecodeBinaryPositionRejectsBadLength(t *testing.T) {
	good := binaryPosition(0, 0, 0, 0, 0, 0, "20261219173349")
	for _, n := range []int{0, 1, n9m.BinaryPayloadLen - 1, n9m.BinaryPayloadLen + 1, 80} {
		buf := good
		if n > len(good) {
			buf = make([]byte, n)
			copy(buf, good)
		}
		_, err := n9m.DecodeBinaryPosition(buf[:n], time.UTC)
		if err == nil {
			t.Errorf("length %d accepted", n)
			continue
		}
		if !strings.HasPrefix(err.Error(), "n9m: ") {
			t.Errorf("length %d error %q lacks n9m prefix", n, err)
		}
	}
}

func TestDecodeBinaryPositionRejectsBadCoordinate(t *testing.T) {
	const sign = uint32(1) << 31
	for _, tt := range []struct {
		name     string
		lon, lat uint32
	}{
		{"latitude past the pole", 0, 90_000_001},
		{"latitude past the south pole", 0, sign | 90_000_001},
		{"longitude past the antimeridian", 180_000_001, 0},
		{"longitude far past it", sign | 360_000_000, 0},
		{"all magnitude bits set", 0x7fffffff, 0x7fffffff},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := n9m.DecodeBinaryPosition(binaryPosition(tt.lon, tt.lat, 0, 0, 0, 0, "20261219173349"), time.UTC)
			if err == nil {
				t.Errorf("longitude %#x, latitude %#x accepted", tt.lon, tt.lat)
				return
			}
			if !strings.HasPrefix(err.Error(), "n9m: ") {
				t.Errorf("error %q lacks n9m prefix", err)
			}
		})
	}
}

func TestDecodeBinaryPositionRejectsBadTime(t *testing.T) {
	for _, tt := range []struct{ name, clock string }{
		{"empty", "00000000000000"},
		{"year 1970", "19700101000000"},
		{"year 9999", "99991231235959"},
		{"month 13", "20261312093000"},
		{"day 32", "20260932093000"},
		{"February 30", "20260230093000"},
		{"hour 24", "20260912243000"},
		{"minute 60", "20260912096000"},
		{"second 60", "20260912093060"},
		{"not digits", "2026121917334x"},
		{"zero bytes", "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := n9m.DecodeBinaryPosition(binaryPosition(0, 0, 0, 0, 0, 0, tt.clock), time.UTC)
			if err == nil {
				t.Errorf("clock %q accepted", tt.clock)
				return
			}
			if !strings.HasPrefix(err.Error(), "n9m: ") {
				t.Errorf("error %q lacks n9m prefix", err)
			}
		})
	}
}

// A device clock has no zone, so the caller's location has to be applied.
func TestDecodeBinaryPositionLocation(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*3600)
	p, err := n9m.DecodeBinaryPosition(binaryPosition(0, 0, 0, 0, 0, 0, "20261219173349"), zone)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(p.Time.Format(time.RFC3339), "+08:00") {
		t.Errorf("time %s is not in the given zone", p.Time)
	}
}

func FuzzDecodeBinaryPosition(f *testing.F) {
	f.Add(make([]byte, n9m.BinaryPayloadLen))
	f.Add(binaryPosition(151209290, uint32(1)<<31|33868820, 0, 9940, 1209, 1, "20261219173349"))
	f.Fuzz(func(t *testing.T, payload []byte) {
		p, err := n9m.DecodeBinaryPosition(payload, time.UTC)
		if err != nil {
			return
		}
		if p.Latitude < -90 || p.Latitude > 90 || p.Longitude < -180 || p.Longitude > 180 {
			t.Fatalf("out-of-range position %f, %f", p.Latitude, p.Longitude)
		}
	})
}
