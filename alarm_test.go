package n9m_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/assettrackhq/n9m"
)

// The two AD Plus 2.0 samples share an EVTUUID: CMDTYPE 1, then CMDTYPE 0 257
// seconds later. They read as the start and end of one alarm.
func TestAlarmSamples(t *testing.T) {
	zone := time.FixedZone("SAST", 2*3600)
	for _, tt := range []struct {
		file     string
		cmdNo    int
		cmdType  int
		start    bool
		epoch    int64
		lat, lon float64
		valid    bool
	}{
		{"testdata/adplus2/alarm-1.json", 248774657, 1, true, 1739870205, 0, 0, false},
		{"testdata/adplus2/alarm-2.json", 248774658, 0, false, 1739870462, -33.918861, 18.423300, true},
	} {
		t.Run(tt.file, func(t *testing.T) {
			a, err := parseFile(t, tt.file).Alarm(zone)
			if err != nil {
				t.Fatal(err)
			}
			if a.Type != 105 {
				t.Errorf("type %d", a.Type)
			}
			if a.Name != "Truck GPS Alarm" {
				t.Errorf("name %q", a.Name)
			}
			if a.Source != "GPS_ALARM" {
				t.Errorf("source %q", a.Source)
			}
			if a.UUID != "3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b" {
				t.Errorf("uuid %q", a.UUID)
			}
			if a.CmdNo != tt.cmdNo {
				t.Errorf("cmdno %d, want %d", a.CmdNo, tt.cmdNo)
			}
			if a.CmdType != tt.cmdType {
				t.Errorf("cmdtype %d, want %d", a.CmdType, tt.cmdType)
			}
			if a.Start != tt.start {
				t.Errorf("start %v, want %v", a.Start, tt.start)
			}
			if want := time.Unix(tt.epoch, 0).UTC(); !a.Time.Equal(want) {
				t.Errorf("time %s, want %s", a.Time, want)
			}
			if a.Position == nil {
				t.Fatal("no position")
			}
			if a.Position.Latitude != tt.lat || a.Position.Longitude != tt.lon {
				t.Errorf("position %f, %f; want %f, %f", a.Position.Latitude, a.Position.Longitude, tt.lat, tt.lon)
			}
			if a.Position.Valid != tt.valid {
				t.Errorf("position valid %v, want %v", a.Position.Valid, tt.valid)
			}
			if a.Position.Time.IsZero() {
				t.Error("position has no time")
			}
			if a.Position.Time.Location() != zone {
				t.Errorf("position time zone %s, want the zone passed in", a.Position.Time.Location())
			}
			for _, key := range []string{"ALARMTYPE", "ALARMNAME", "SER", "EVTUUID", "CMDNO", "CMDTYPE", "CURRENTTIME", "P"} {
				if _, ok := a.Extra[key]; ok {
					t.Errorf("typed field %s also in Extra", key)
				}
			}
			// alarm-2 has no ATYPE; the rest are in both captures.
			for _, key := range []string{"ALARMAS", "ALARMCOUNT", "ALARMUID", "CTS", "L", "LCH", "REAL", "RUN", "SECNO", "TRIGGERTYPE"} {
				if _, ok := a.Extra[key]; !ok {
					t.Errorf("Extra lacks %s", key)
				}
			}
		})
	}
}

func TestAlarmPositionTime(t *testing.T) {
	zone := time.FixedZone("SAST", 2*3600)
	a, err := parseFile(t, "testdata/adplus2/alarm-1.json").Alarm(zone)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2025, 2, 18, 9, 16, 50, 0, zone)
	if !a.Position.Time.Equal(want) {
		t.Errorf("position time %s, want %s", a.Position.Time, want)
	}
}

func TestAlarmExtra(t *testing.T) {
	a, err := parseFile(t, "testdata/adplus2/alarm-1.json").Alarm(time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"ALARMAS":     "1",
		"ALARMCOUNT":  "1",
		"ALARMUID":    "0",
		"ATYPE":       "0",
		"CTS":         "0",
		"L":           "1",
		"LCH":         "0",
		"REAL":        "1",
		"RUN":         "7",
		"SECNO":       "0",
		"TRIGGERTYPE": "1",
	} {
		if got := string(a.Extra[key]); got != want {
			t.Errorf("Extra[%s] = %s, want %s", key, got, want)
		}
	}

	// An unknown parameter is kept rather than dropped.
	a, err = alarmFrom(t, `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM",`+
		`"EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205,`+
		`"FOO":{"A":2},"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"0"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(a.Extra["FOO"]); got != `{"A":2}` {
		t.Errorf("Extra[FOO] = %s", got)
	}
}

func TestAlarmWrongKind(t *testing.T) {
	if _, err := parseFile(t, "testdata/keepalive.json").Alarm(time.UTC); err == nil {
		t.Error("a keepalive decoded as an alarm")
	}
	if _, err := parseFile(t, "testdata/counting.json").Alarm(time.UTC); err == nil {
		t.Error("a counting event decoded as an alarm")
	}
}

func alarmFrom(t *testing.T, parameter string) (*n9m.Alarm, error) {
	t.Helper()
	m, err := n9m.Parse([]byte(`{"MODULE":"EVEM","OPERATION":"SENDALARMINFO","PARAMETER":` + parameter + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return m.Alarm(time.UTC)
}

func TestAlarmBounds(t *testing.T) {
	for _, tt := range []struct{ name, parameter string }{
		{"negative type", `{"ALARMTYPE":-1,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205,"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"0"}}`},
		{"negative cmdno", `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":-3,"CMDTYPE":1,"CURRENTTIME":1739870205,"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"0"}}`},
		{"negative cmdtype", `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":-1,"CURRENTTIME":1739870205,"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"0"}}`},
		{"missing alarmtype", `{"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205}`},
		{"null alarmtype", `{"ALARMTYPE":null,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205}`},
		{"missing cmdtype", `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CURRENTTIME":1739870205}`},
		{"null cmdtype", `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":null,"CURRENTTIME":1739870205}`},
		{"missing cmdno", `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDTYPE":1,"CURRENTTIME":1739870205,"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"0"}}`},
		{"non-integer cmdno", `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1.5,"CMDTYPE":1,"CURRENTTIME":1739870205,"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"0"}}`},
		{"cmdno past int64", `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1e30,"CMDTYPE":1,"CURRENTTIME":1739870205,"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"0"}}`},
		{"position without time", `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205,"P":{"C":0,"J":"0","S":0,"V":1,"W":"0"}}`},
		{"NaN latitude", `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205,"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"NaN"}}`},
		{"latitude past pole", `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205,"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"90.1"}}`},
		{"longitude past antimeridian", `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205,"P":{"C":0,"J":"-180.1","S":0,"T":"20250218091650","V":1,"W":"0"}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if a, err := alarmFrom(t, tt.parameter); err == nil {
				t.Errorf("accepted %+v", a)
			}
		})
	}
}

func TestAlarmAbsentPosition(t *testing.T) {
	for _, tt := range []struct {
		name      string
		parameter string
	}{
		{"missing", `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205}`},
		{"null", `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205,"P":null}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, err := alarmFrom(t, tt.parameter)
			if err != nil {
				t.Fatal(err)
			}
			if a.Position != nil {
				t.Errorf("position %+v, want nil", a.Position)
			}
		})
	}
}

func TestAlarmCmdType(t *testing.T) {
	for _, cmdType := range []int{0, 1, 2, 257} {
		t.Run(fmt.Sprint(cmdType), func(t *testing.T) {
			parameter := fmt.Sprintf(`{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM",`+
				`"EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":%d,"CURRENTTIME":1739870205}`, cmdType)
			a, err := alarmFrom(t, parameter)
			if err != nil {
				t.Fatal(err)
			}
			if a.CmdType != cmdType {
				t.Errorf("CmdType %d, want %d", a.CmdType, cmdType)
			}
			if a.Start != (cmdType == 1) {
				t.Errorf("Start %v for CMDTYPE %d", a.Start, cmdType)
			}
		})
	}
}

func TestAlarmZeroType(t *testing.T) {
	a, err := alarmFrom(t, `{"ALARMTYPE":0,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM",`+
		`"EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":0,"CURRENTTIME":1739870205}`)
	if err != nil {
		t.Fatal(err)
	}
	if a.Type != 0 || a.CmdType != 0 {
		t.Errorf("Type %d, CmdType %d, want 0, 0", a.Type, a.CmdType)
	}
}

func TestAlarmRejectsBadUUID(t *testing.T) {
	for _, tt := range []struct {
		name string
		uuid string
		ok   bool
	}{
		{"sample", "3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b", true},
		{"upper case", "3F2A1C9E-7B6D-4E5F-8A9B-0C1D2E3F4A5B", true},
		{"empty", "", false},
		{"short", "3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5", false},
		{"long", "3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5bb", false},
		{"no hyphens", "3f2a1c9e7b6d4e5f8a9b0c1d2e3f4a5b", false},
		{"wrong hyphen", "3f2a1c9e7-b6d-4e5f-8a9b-0c1d2e3f4a5b", false},
		{"non-hex", "3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5z", false},
		{"braced", "{3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b}", false},
		{"space", "3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5 ", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			parameter := fmt.Sprintf(`{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM",`+
				`"EVTUUID":%q,"CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205,`+
				`"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"0"}}`, tt.uuid)
			_, err := alarmFrom(t, parameter)
			if (err == nil) != tt.ok {
				t.Errorf("EVTUUID %q: err %v, want ok %v", tt.uuid, err, tt.ok)
			}
		})
	}
}

func TestAlarmStrings(t *testing.T) {
	for _, tt := range []struct {
		name string
		key  string
		val  string
		ok   bool
	}{
		{"name with spaces", "ALARMNAME", `"Truck GPS Alarm"`, true},
		{"name longest", "ALARMNAME", `"` + strings.Repeat("a", n9m.MaxAlarmNameLen) + `"`, true},
		{"name too long", "ALARMNAME", `"` + strings.Repeat("a", n9m.MaxAlarmNameLen+1) + `"`, false},
		{"name empty", "ALARMNAME", `""`, false},
		{"name newline", "ALARMNAME", `"Truck\nAlarm"`, false},
		{"name NUL", "ALARMNAME", `"Truck\u0000Alarm"`, false},
		{"name DEL", "ALARMNAME", `"Truck\u007fAlarm"`, false},
		{"name non-ASCII", "ALARMNAME", `"Truck \u00e9"`, true},
		{"source", "SER", `"GPS_ALARM"`, true},
		{"source longest", "SER", `"` + strings.Repeat("A", n9m.MaxAlarmSourceLen) + `"`, true},
		{"source too long", "SER", `"` + strings.Repeat("A", n9m.MaxAlarmSourceLen+1) + `"`, false},
		{"source empty", "SER", `""`, false},
		{"source space", "SER", `"GPS ALARM"`, false},
		{"source newline", "SER", `"GPS\nALARM"`, false},
		{"source escape", "SER", `"\u001b[2J"`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var parameter string
			switch tt.key {
			case "ALARMNAME":
				parameter = fmt.Sprintf(`{"ALARMTYPE":105,"ALARMNAME":%s,"SER":"GPS_ALARM",`+
					`"EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205,`+
					`"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"0"}}`, tt.val)
			default:
				parameter = fmt.Sprintf(`{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":%s,`+
					`"EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205,`+
					`"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"0"}}`, tt.val)
			}
			_, err := alarmFrom(t, parameter)
			if (err == nil) != tt.ok {
				t.Errorf("%s %s: err %v, want ok %v", tt.key, tt.val, err, tt.ok)
			}
		})
	}
}

func TestAlarmTimeBounds(t *testing.T) {
	for _, tt := range []struct {
		name string
		time string
		ok   bool
	}{
		{"sample", "1739870205", true},
		{"first second of 2000", "946684800", true},
		{"last second of 2100", "4133980799", true},
		{"zero", "0", false},
		{"negative", "-1", false},
		{"before 2000", "946684799", false},
		{"after 2100", "4133980800", false},
		{"max int64", "9223372036854775807", false},
		{"min int64", "-9223372036854775808", false},
		{"not a number", `"1739870205"`, false},
		{"fraction", "1739870205.5", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			parameter := fmt.Sprintf(`{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM",`+
				`"EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":%s,`+
				`"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"0"}}`, tt.time)
			_, err := alarmFrom(t, parameter)
			if (err == nil) != tt.ok {
				t.Errorf("CURRENTTIME %s: err %v, want ok %v", tt.time, err, tt.ok)
			}
		})
	}

	// Missing CURRENTTIME is not a zero time; it is rejected.
	parameter := `{"ALARMTYPE":105,"ALARMNAME":"Truck GPS Alarm","SER":"GPS_ALARM",` +
		`"EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,` +
		`"P":{"C":0,"J":"0","S":0,"T":"20250218091650","V":1,"W":"0"}}`
	if _, err := alarmFrom(t, parameter); err == nil {
		t.Error("an alarm without CURRENTTIME was accepted")
	}
}

func TestAckAlarm(t *testing.T) {
	got := string(n9m.AckAlarm("5f3c1a0b", 248774657))
	want := `{"MODULE":"EVEM","SESSION":"5f3c1a0b","OPERATION":"SENDALARMINFO","RESPONSE":{"ERRORCODE":0,"ERRORCAUSE":"","CMDNO":248774657}}`
	if got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	if _, err := n9m.Parse([]byte(got)); err != nil {
		t.Fatalf("the answer is not valid JSON: %v", err)
	}

	// The session comes from the device and is escaped like the other answers.
	got = string(n9m.AckAlarm(`","ERRORCODE":1,"X":"`, 1))
	if _, err := n9m.Parse([]byte(got)); err != nil {
		t.Errorf("a session that looks like JSON broke the answer: %v", err)
	}
}

func TestAlarmNameAcceptsUTF8RejectsControl(t *testing.T) {
	for name, ok := range map[string]bool{
		"Truck GPS Alarm": true,
		"GPS报警":           true,
		"line\nbreak":     false,
		"esc\x1b[31m":     false,
		"":                false,
	} {
		raw := `{"MODULE":"EVEM","OPERATION":"SENDALARMINFO","PARAMETER":{"ALARMNAME":` + jsonString(name) + `,"ALARMTYPE":105,"SER":"GPS_ALARM","EVTUUID":"3f2a1c9e-7b6d-4e5f-8a9b-0c1d2e3f4a5b","CMDNO":1,"CMDTYPE":1,"CURRENTTIME":1739870205}}`
		m, err := n9m.Parse([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.Alarm(nil); (err == nil) != ok {
			t.Errorf("%q: err %v, want ok=%v", name, err, ok)
		}
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
