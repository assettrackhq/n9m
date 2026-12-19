package n9m_test

import (
	"testing"
	"time"

	"github.com/assettrackhq/n9m"
)

func TestIOStatusGolden(t *testing.T) {
	loc := time.FixedZone("AEST", 10*3600)
	m := parseFile(t, "testdata/adplus2/io-status.json")
	if got := m.Kind(); got != n9m.KindIOStatus {
		t.Fatalf("kind %s, want %s", got, n9m.KindIOStatus)
	}
	s, err := m.IOStatus(loc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Ignition == nil || !*s.Ignition {
		t.Errorf("ignition %v, want true", s.Ignition)
	}
	if s.Position == nil {
		t.Fatal("no position")
	}
	if want := time.Date(2026, 12, 19, 17, 34, 20, 0, loc); !s.Position.Time.Equal(want) {
		t.Errorf("time %s, want %s", s.Position.Time, want)
	}
	if s.Position.Latitude != -33.868820 || s.Position.Longitude != 151.209290 {
		t.Errorf("position %f, %f", s.Position.Latitude, s.Position.Longitude)
	}
	if !s.Position.Valid {
		t.Error("position reported as unusable")
	}
	if s.Position.Speed != 0 || s.Position.Heading != 9940 || s.Position.Altitude != 1209 {
		t.Errorf("speed %d, heading %d, altitude %d", s.Position.Speed, s.Position.Heading, s.Position.Altitude)
	}
}

func ioStatusPayload(t *testing.T, parameter string) (*n9m.IOStatus, error) {
	t.Helper()
	m, err := n9m.Parse([]byte(`{"MODULE":"DEVEMM","OPERATION":"UPDATEIOSTATUS","PARAMETER":` + parameter + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return m.IOStatus(time.UTC)
}

func TestIOStatusAbsentParts(t *testing.T) {
	s, err := ioStatusPayload(t, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if s.Ignition != nil || s.Position != nil {
		t.Errorf("empty report decoded to %+v", s)
	}

	s, err = ioStatusPayload(t, `{"ACC":{"A":0}}`)
	if err != nil {
		t.Fatal(err)
	}
	if s.Ignition == nil || *s.Ignition {
		t.Errorf("ignition %v, want false", s.Ignition)
	}
	if s.Position != nil {
		t.Error("position decoded from a report without P")
	}

	s, err = ioStatusPayload(t, `{"P":{"W":"1","J":"2","T":"20260912093000"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if s.Ignition != nil {
		t.Errorf("ignition %v without ACC", s.Ignition)
	}
	if s.Position == nil {
		t.Fatal("no position")
	}

	s, err = ioStatusPayload(t, `{"P":null}`)
	if err != nil {
		t.Fatal(err)
	}
	if s.Position != nil {
		t.Errorf("position decoded from a null P: %+v", s.Position)
	}
}

func TestIOStatusEarlierOperation(t *testing.T) {
	m, err := n9m.Parse([]byte(`{"MODULE":"DEVEMM","OPERATION":"UPDATEIOSTATUSINFO","PARAMETER":{"ACC":{"A":1}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Kind(); got != n9m.KindIOStatus {
		t.Fatalf("kind %s, want %s", got, n9m.KindIOStatus)
	}
	s, err := m.IOStatus(time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if s.Ignition == nil || !*s.Ignition {
		t.Errorf("ignition %v, want true", s.Ignition)
	}
}

func TestIOStatusRejectsBadInput(t *testing.T) {
	for _, tt := range []struct{ name, parameter string }{
		{"unknown ACC shape", `{"ACC":[1]}`},
		{"non-integer ACC", `{"ACC":{"A":1.5}}`},
		{"P not an object", `{"P":1}`},
		{"P without time", `{"P":{"W":"1","J":"2"}}`},
		{"P bad coordinate", `{"P":{"W":"north","J":"2","T":"20260912093000"}}`},
		{"P NaN coordinate", `{"P":{"W":"NaN","J":"2","T":"20260912093000"}}`},
		{"P latitude past pole", `{"P":{"W":"91","J":"2","T":"20260912093000"}}`},
		{"P longitude past antimeridian", `{"P":{"W":"1","J":"181","T":"20260912093000"}}`},
		{"P impossible time", `{"P":{"W":"1","J":"2","T":"20261312093000"}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if s, err := ioStatusPayload(t, tt.parameter); err == nil {
				t.Errorf("accepted %+v", s)
			}
		})
	}
}

func TestIOStatusWrongKind(t *testing.T) {
	if _, err := parseFile(t, "testdata/adplus2/keepalive.json").IOStatus(time.UTC); err == nil {
		t.Error("a keepalive decoded as an IO status report")
	}
}
