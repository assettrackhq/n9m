package n9m_test

import (
	"bytes"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/assettrackhq/n9m"
)

func parseFile(t *testing.T, name string) *n9m.Message {
	t.Helper()
	payload, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	m, err := n9m.Parse(bytes.TrimRight(payload, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestCounting(t *testing.T) {
	bogota := time.FixedZone("-05", -5*3600)
	e, err := parseFile(t, "testdata/counting.json").Counting(bogota)
	if err != nil {
		t.Fatal(err)
	}
	if e.CmdNo != 41 {
		t.Errorf("cmdno %d", e.CmdNo)
	}
	if e.On != 3 || e.Off != 1 {
		t.Errorf("counted %d on and %d off", e.On, e.Off)
	}
	if e.Door() != n9m.DoorFront {
		t.Errorf("door %s for DOORID %d", e.Door(), e.DoorID)
	}
	if !e.Valid() {
		t.Error("position reported as unusable")
	}
	if e.Lat != 6.26577 || e.Lon != -75.54688 {
		t.Errorf("position %f, %f", e.Lat, e.Lon)
	}
	if want := time.Date(2026, 9, 12, 9, 30, 0, 0, bogota); !e.Time.Equal(want) {
		t.Errorf("time %s, want %s", e.Time, want)
	}
}

func TestCountingDoors(t *testing.T) {
	for _, tt := range []struct {
		doorID int
		want   n9m.Door
	}{{0, n9m.DoorFront}, {1, n9m.DoorFront}, {2, n9m.DoorRear}, {3, n9m.DoorRear}} {
		e := countingEvent(t, tt.doorID, 1, 0, "6.26577", "-75.54688")
		if got := e.Door(); got != tt.want {
			t.Errorf("DOORID %d maps to %s, want %s", tt.doorID, got, tt.want)
		}
	}
}

func TestCountingNoFix(t *testing.T) {
	e := countingEvent(t, 1, 1, 0, "0", "0")
	if e.Valid() {
		t.Error("0,0 reported as a usable position")
	}
}

// A device that reconnects resends what it has not seen acknowledged. The same event
// has to fingerprint the same, and a different one differently.
func TestCountingFingerprint(t *testing.T) {
	first := countingEvent(t, 1, 3, 1, "6.26577", "-75.54688")
	resent := countingEvent(t, 1, 3, 1, "6.26577", "-75.54688")
	if first.Fingerprint() != resent.Fingerprint() {
		t.Error("a resent event fingerprints differently from the original")
	}

	others := []*n9m.CountingEvent{
		countingEvent(t, 1, 4, 1, "6.26577", "-75.54688"), // one more boarding
		countingEvent(t, 1, 3, 2, "6.26577", "-75.54688"), // one more alighting
		countingEvent(t, 2, 3, 1, "6.26577", "-75.54688"), // the other door
		countingEvent(t, 1, 3, 1, "6.26580", "-75.54688"), // moved
	}
	for _, other := range others {
		if other.Fingerprint() == first.Fingerprint() {
			t.Errorf("a different event fingerprints the same: %+v", other)
		}
	}
}

func TestCountingBadCoordinate(t *testing.T) {
	m, err := n9m.Parse([]byte(`{"MODULE":"DEVEMM","OPERATION":"UPPSTATISTICS","PARAMETER":{"UPP":1,"P":{"W":"north","J":"0","T":"20260912093000"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Counting(time.UTC); err == nil {
		t.Error("an unparsable latitude was accepted")
	}
}

func TestCountingWrongKind(t *testing.T) {
	if _, err := parseFile(t, "testdata/keepalive.json").Counting(time.UTC); err == nil {
		t.Error("a keepalive decoded as a counting event")
	}
}

func countingEvent(t *testing.T, doorID, on, off int, lat, lon string) *n9m.CountingEvent {
	t.Helper()
	payload := fmt.Sprintf(
		`{"MODULE":"DEVEMM","OPERATION":"UPPSTATISTICS","PARAMETER":{"CMDNO":41,"UPP":%d,"DOWNP":%d,"DOORID":%d,`+
			`"P":{"W":%q,"J":%q,"T":"20260912093000"}},"SESSION":"abc"}`, on, off, doorID, lat, lon)
	m, err := n9m.Parse([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	e, err := m.Counting(time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	return e
}
