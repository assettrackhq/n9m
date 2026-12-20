package n9m_test

import (
	"fmt"
	"strings"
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

	for _, tt := range []struct{ name, parameter string }{
		{"missing A", `{"ACC":{}}`},
		{"null A", `{"ACC":{"A":null}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, err := ioStatusPayload(t, tt.parameter)
			if err != nil {
				t.Fatal(err)
			}
			if s.Ignition != nil {
				t.Errorf("ignition %v without ACC.A, want nil", s.Ignition)
			}
		})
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

func TestIOStatusInfoGolden(t *testing.T) {
	m := parseFile(t, "testdata/mdvr/io-status-info.json")
	if got := m.Kind(); got != n9m.KindIOStatus {
		t.Fatalf("kind %s, want %s", got, n9m.KindIOStatus)
	}
	s, err := m.IOStatus(time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if s.Ignition != nil || s.Position != nil {
		t.Errorf("AD Plus 2.0 fields set: %+v", s)
	}
	want := []n9m.Input{
		{No: 1, Name: "Sensor1", Short: "S1", State: 1, Value: 19},
		{No: 2, Name: "Sensor2", Short: "S2", State: 1, Value: 20},
		{No: 3, Name: "Sensor3", Short: "S3", State: 0, Value: 0},
	}
	if len(s.Inputs) != len(want) {
		t.Fatalf("inputs %+v, want %+v", s.Inputs, want)
	}
	for i := range want {
		if s.Inputs[i] != want[i] {
			t.Errorf("input %d is %+v, want %+v", i, s.Inputs[i], want[i])
		}
	}
	if s.Serial == nil || *s.Serial != 93 {
		t.Errorf("serial %v, want 93", s.Serial)
	}
	if s.Real == nil || *s.Real != 0 {
		t.Errorf("real %v, want 0", s.Real)
	}
	if want := time.Unix(1797698677, 0).UTC(); !s.Time.Equal(want) {
		t.Errorf("time %s, want %s", s.Time, want)
	}
}

func TestIOStatusInfoTimeIsUTC(t *testing.T) {
	m := parseFile(t, "testdata/mdvr/io-status-info.json")
	for _, loc := range []*time.Location{
		time.UTC,
		time.FixedZone("UTC+8", 8*3600),
		time.FixedZone("UTC-5", -5*3600),
		nil,
	} {
		s, err := m.IOStatus(loc)
		if err != nil {
			t.Fatal(err)
		}
		if want := time.Unix(1797698677, 0).UTC(); !s.Time.Equal(want) || s.Time.Location() != time.UTC {
			t.Errorf("loc %v: time %s, want %s in UTC", loc, s.Time, want)
		}
	}
}

func ioStatusInfoPayload(t *testing.T, parameter string) (*n9m.IOStatus, error) {
	t.Helper()
	m, err := n9m.Parse([]byte(`{"MODULE":"DEVEMM","OPERATION":"UPDATEIOSTATUSINFO","PARAMETER":` + parameter + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return m.IOStatus(time.UTC)
}

func TestIOStatusInfoAbsentFields(t *testing.T) {
	s, err := ioStatusInfoPayload(t, `{"IO":[]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Inputs) != 0 || s.Serial != nil || s.Real != nil || !s.Time.IsZero() {
		t.Errorf("empty info decoded to %+v", s)
	}

	s, err = ioStatusPayload(t, `{"ACC":{"A":1}}`)
	if err != nil {
		t.Fatal(err)
	}
	if s.Inputs != nil || s.Serial != nil || s.Real != nil || !s.Time.IsZero() {
		t.Errorf("AD Plus 2.0 status carries info fields: %+v", s)
	}
}

func TestIOStatusInfoAcceptsUTF8NameAndLimits(t *testing.T) {
	s, err := ioStatusInfoPayload(t, `{"IO":[{"SNO":1,"NAME":"传感器","NSER":"S1","S":1,"U":0}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Inputs) != 1 || s.Inputs[0].Name != "传感器" {
		t.Errorf("inputs %+v", s.Inputs)
	}

	parameter := `{"IO":[{"SNO":64,"NAME":"` + strings.Repeat("A", n9m.MaxInputNameLen) +
		`","NSER":"` + strings.Repeat("S", n9m.MaxInputShortLen) + `","S":1,"U":1}]}`
	if _, err := ioStatusInfoPayload(t, parameter); err != nil {
		t.Error(err)
	}
}

func TestIOStatusInfoTimeBounds(t *testing.T) {
	first := time.Date(n9m.MinYear, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	past := time.Date(n9m.MaxYear+1, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	for _, tt := range []struct {
		name string
		time string
		ok   bool
	}{
		{"first second", fmt.Sprint(first), true},
		{"last second", fmt.Sprint(past - 1), true},
		{"zero", "0", false},
		{"negative", "-1", false},
		{"before MinYear", fmt.Sprint(first - 1), false},
		{"after MaxYear", fmt.Sprint(past), false},
		{"max int64", "9223372036854775807", false},
		{"fraction", fmt.Sprintf("%d.5", first), false},
		{"string", fmt.Sprintf("%q", fmt.Sprint(first)), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, err := ioStatusInfoPayload(t, `{"TIMESTAMP":`+tt.time+`}`)
			if (err == nil) != tt.ok {
				t.Errorf("TIMESTAMP %s: %+v, %v; want ok %v", tt.time, s, err, tt.ok)
			}
		})
	}
}

func TestIOStatusInfoRejectsBadInput(t *testing.T) {
	for _, tt := range []struct{ name, parameter string }{
		{"IO not an array", `{"IO":{}}`},
		{"missing SNO", `{"IO":[{"NAME":"Sensor","NSER":"S1"}]}`},
		{"SNO zero", `{"IO":[{"SNO":0,"NAME":"Sensor","NSER":"S1"}]}`},
		{"SNO 65", `{"IO":[{"SNO":65,"NAME":"Sensor","NSER":"S1"}]}`},
		{"SNO negative", `{"IO":[{"SNO":-1,"NAME":"Sensor","NSER":"S1"}]}`},
		{"SNO fraction", `{"IO":[{"SNO":1.5,"NAME":"Sensor","NSER":"S1"}]}`},
		{"missing NAME", `{"IO":[{"SNO":1,"NSER":"S1"}]}`},
		{"NAME newline", `{"IO":[{"SNO":1,"NAME":"Sen\nsor","NSER":"S1"}]}`},
		{"NAME NUL", `{"IO":[{"SNO":1,"NAME":"Sen\u0000sor","NSER":"S1"}]}`},
		{"NAME too long", `{"IO":[{"SNO":1,"NAME":"` + strings.Repeat("A", n9m.MaxInputNameLen+1) + `","NSER":"S1"}]}`},
		{"missing NSER", `{"IO":[{"SNO":1,"NAME":"Sensor"}]}`},
		{"NSER space", `{"IO":[{"SNO":1,"NAME":"Sensor","NSER":"S 1"}]}`},
		{"NSER escape", `{"IO":[{"SNO":1,"NAME":"Sensor","NSER":"\u001b[2J"}]}`},
		{"NSER too long", `{"IO":[{"SNO":1,"NAME":"Sensor","NSER":"` + strings.Repeat("S", n9m.MaxInputShortLen+1) + `"}]}`},
		{"negative S", `{"IO":[{"SNO":1,"NAME":"Sensor","NSER":"S1","S":-1}]}`},
		{"negative U", `{"IO":[{"SNO":1,"NAME":"Sensor","NSER":"S1","U":-1}]}`},
		{"negative SERIAL", `{"SERIAL":-1}`},
		{"negative REAL", `{"REAL":-1}`},
		{"fraction SERIAL", `{"SERIAL":1.5}`},
		{"TIMESTAMP out of window", `{"TIMESTAMP":0}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if s, err := ioStatusInfoPayload(t, tt.parameter); err == nil {
				t.Errorf("accepted %+v", s)
			} else if !strings.HasPrefix(err.Error(), "n9m: ") {
				t.Errorf("error %q is not prefixed n9m: ", err)
			}
		})
	}
}
