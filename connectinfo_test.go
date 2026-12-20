package n9m_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/assettrackhq/n9m"
)

func TestConnectInfoGolden(t *testing.T) {
	m := parseFile(t, "testdata/adplus2/connect.json")
	if got := m.Kind(); got != n9m.KindConnect {
		t.Fatalf("kind %s, want %s", got, n9m.KindConnect)
	}
	info, err := m.ConnectInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.DSNO != "00D2000001" {
		t.Errorf("DSNO %q", info.DSNO)
	}
	if info.Model != "ADPLUS2.0-STANDARD" {
		t.Errorf("model %q", info.Model)
	}
	if info.Channels != 4 {
		t.Errorf("channels %d", info.Channels)
	}
	if info.Firmware != "1.0.6" {
		t.Errorf("firmware %q", info.Firmware)
	}
	if info.EV != "V2.0" {
		t.Errorf("EV %q", info.EV)
	}
	if info.Company != "STREAMAX" {
		t.Errorf("company %q", info.Company)
	}
	if info.CNAME != "CUSTOM_STREAMAX" {
		t.Errorf("CNAME %q", info.CNAME)
	}
	if info.EID != "EXAMPLE" {
		t.Errorf("EID %q", info.EID)
	}
	if info.Plate != "" || info.ICCID != "" {
		t.Errorf("plate %q, ICCID %q", info.Plate, info.ICCID)
	}
	if info.NET != 2 || info.DEVTYPE != 1 || info.DEVCLASS != 4 || info.MTYPE != 241 || info.STYPE != 234 {
		t.Errorf("NET %d, DEVTYPE %d, DEVCLASS %d, MTYPE %d, STYPE %d",
			info.NET, info.DEVTYPE, info.DEVCLASS, info.MTYPE, info.STYPE)
	}
	if len(info.Raw) != 27 {
		t.Errorf("raw holds %d keys, want 27", len(info.Raw))
	}
	for key, want := range map[string]string{
		"AUTOCAR": `""`,
		"CID":     `0`,
		"DSNO":    `"00D2000001"`,
		"LINENO":  `""`,
		"UNAME":   `""`,
	} {
		if got := string(info.Raw[key]); got != want {
			t.Errorf("raw %s = %s, want %s", key, got, want)
		}
	}
}

// The earlier captures carry only the serial number and nothing else.
func TestConnectInfoMinimal(t *testing.T) {
	info, err := parseFile(t, "testdata/connect.json").ConnectInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.DSNO != "00E4006A50" {
		t.Errorf("DSNO %q", info.DSNO)
	}
	if len(info.Raw) != 1 || string(info.Raw["DSNO"]) != `"00E4006A50"` {
		t.Errorf("raw %v", info.Raw)
	}
}

func connectInfoPayload(t *testing.T, parameter string) (*n9m.ConnectInfo, error) {
	t.Helper()
	m, err := n9m.Parse([]byte(`{"MODULE":"CERTIFICATE","OPERATION":"CONNECT","PARAMETER":` + parameter + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return m.ConnectInfo()
}

func TestConnectInfoRejectsBadStrings(t *testing.T) {
	for _, tt := range []struct{ name, parameter string }{
		{"no DSNO", `{}`},
		{"bad DSNO", `{"DSNO":"00D2 000001"}`},
		{"model with newline", `{"DSNO":"1","DEVNAME":"ADPLUS2.0\nSTANDARD"}`},
		{"model too long", `{"DSNO":"1","DEVNAME":"` + strings.Repeat("A", 65) + `"}`},
		{"firmware too long", `{"DSNO":"1","PRO":"` + strings.Repeat("A", 33) + `"}`},
		{"EV non-ASCII", `{"DSNO":"1","EV":"V2.0\u00e9"}`},
		{"company with space", `{"DSNO":"1","CPN":"STREAM AX"}`},
		{"CNAME with NUL", `{"DSNO":"1","CNAME":"CUSTOM\u0000STREAMAX"}`},
		{"EID too long", `{"DSNO":"1","EID":"` + strings.Repeat("A", 65) + `"}`},
		{"plate with escape", `{"DSNO":"1","CARNUM":"ABC\u001b123"}`},
		{"plate too long", `{"DSNO":"1","CARNUM":"` + strings.Repeat("A", 33) + `"}`},
		{"ICCID too long", `{"DSNO":"1","ICCID":"` + strings.Repeat("A", 33) + `"}`},
		{"wrong string type", `{"DSNO":"1","DEVNAME":4}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if info, err := connectInfoPayload(t, tt.parameter); err == nil {
				t.Errorf("accepted %+v", info)
			}
		})
	}
}

func TestConnectInfoRejectsBadNumbers(t *testing.T) {
	for _, tt := range []struct{ name, parameter string }{
		{"negative CHANNEL", `{"DSNO":"1","CHANNEL":-1}`},
		{"negative NET", `{"DSNO":"1","NET":-1}`},
		{"negative DEVTYPE", `{"DSNO":"1","DEVTYPE":-1}`},
		{"negative DEVCLASS", `{"DSNO":"1","DEVCLASS":-1}`},
		{"negative MTYPE", `{"DSNO":"1","MTYPE":-1}`},
		{"negative STYPE", `{"DSNO":"1","STYPE":-1}`},
		{"fractional CHANNEL", `{"DSNO":"1","CHANNEL":1.5}`},
		{"CHANNEL past int64", `{"DSNO":"1","CHANNEL":1e30}`},
		{"string CHANNEL", `{"DSNO":"1","CHANNEL":"4"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if info, err := connectInfoPayload(t, tt.parameter); err == nil {
				t.Errorf("accepted %+v", info)
			}
		})
	}
}

func TestConnectInfoAcceptsLimits(t *testing.T) {
	p := fmt.Sprintf(`{"DSNO":"1","DEVNAME":%q,"PRO":%q,"CARNUM":%q,"ICCID":%q}`,
		strings.Repeat("A", 64), strings.Repeat("A", 32), "AB-123-CD", strings.Repeat("8", 32))
	if _, err := connectInfoPayload(t, p); err != nil {
		t.Error(err)
	}
}

func TestConnectInfoPlateAcceptsDisplayText(t *testing.T) {
	for _, plate := range []string{"WA 1234", "沪A12345"} {
		p := fmt.Sprintf(`{"DSNO":"1","CARNUM":%q}`, plate)
		info, err := connectInfoPayload(t, p)
		if err != nil {
			t.Errorf("plate %q: %v", plate, err)
			continue
		}
		if info.Plate != plate {
			t.Errorf("plate %q, want %q", info.Plate, plate)
		}
	}
}

func TestConnectInfoWrongKind(t *testing.T) {
	if _, err := parseFile(t, "testdata/adplus2/keepalive.json").ConnectInfo(); err == nil {
		t.Error("a keepalive decoded as a connect")
	}
}

func TestSupportServiceGolden(t *testing.T) {
	m := parseFile(t, "testdata/adplus2/support-service.json")
	if got := m.Kind(); got != n9m.KindSupportService {
		t.Fatalf("kind %s, want %s", got, n9m.KindSupportService)
	}
	services, err := m.SupportService()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		"AFEF": 7, "AFF": 3, "FCOL": 1, "GSPU": 1, "HTTPS": 1,
		"KEYFRAME": 1, "PICKFRAME": 1, "TIMEZONE": 1, "TLS": 1,
	}
	if len(services) != len(want) {
		t.Fatalf("services %v, want %v", services, want)
	}
	for name, value := range want {
		if got, ok := services[name]; !ok || got != value {
			t.Errorf("service %s = %d, %v; want %d", name, got, ok, value)
		}
	}
}

func TestSupportServiceRejectsBadInput(t *testing.T) {
	for _, tt := range []struct{ name, parameter string }{
		{"negative value", `{"AFEF":-1}`},
		{"fractional value", `{"AFEF":1.5}`},
		{"value past int", `{"AFEF":1e30}`},
		{"not an object", `[1,2]`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, err := n9m.Parse([]byte(`{"MODULE":"DEVEMM","OPERATION":"GETSUPPORTSERVICE","PARAMETER":` + tt.parameter + `}`))
			if err != nil {
				t.Fatal(err)
			}
			if services, err := m.SupportService(); err == nil {
				t.Errorf("accepted %v", services)
			}
		})
	}
}

func TestSupportServiceWrongKind(t *testing.T) {
	if _, err := parseFile(t, "testdata/adplus2/dev-info-change.json").SupportService(); err == nil {
		t.Error("a device info change decoded as support services")
	}
}

func TestSupportServiceMissingParameter(t *testing.T) {
	for _, tt := range []struct {
		name    string
		payload string
	}{
		{"absent", `{"MODULE":"DEVEMM","OPERATION":"GETSUPPORTSERVICE"}`},
		{"null", `{"MODULE":"DEVEMM","OPERATION":"GETSUPPORTSERVICE","PARAMETER":null}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, err := n9m.Parse([]byte(tt.payload))
			if err != nil {
				t.Fatal(err)
			}
			if services, err := m.SupportService(); err == nil {
				t.Errorf("accepted %v", services)
			}
		})
	}
}

func TestDevInfoChangeGolden(t *testing.T) {
	m := parseFile(t, "testdata/adplus2/dev-info-change.json")
	if got := m.Kind(); got != n9m.KindDevInfoChange {
		t.Fatalf("kind %s, want %s", got, n9m.KindDevInfoChange)
	}
	change, err := m.DevInfoChange()
	if err != nil {
		t.Fatal(err)
	}
	if len(change) != 1 {
		t.Fatalf("change %v", change)
	}
	if got := string(change["CVSI"]); got != `{"CS":65523}` {
		t.Errorf("CVSI %s", got)
	}
}

func TestDevInfoChangeRejectsBadInput(t *testing.T) {
	for _, tt := range []struct{ name, parameter string }{
		{"array", `[1,2]`},
		{"string", `"x"`},
		{"number", `1`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, err := n9m.Parse([]byte(`{"MODULE":"DEVEMM","OPERATION":"DEVINFOCHANGEUPLOAD","PARAMETER":` + tt.parameter + `}`))
			if err != nil {
				t.Fatal(err)
			}
			if change, err := m.DevInfoChange(); err == nil {
				t.Errorf("accepted %v", change)
			}
		})
	}
}

func TestDevInfoChangeWrongKind(t *testing.T) {
	if _, err := parseFile(t, "testdata/adplus2/support-service.json").DevInfoChange(); err == nil {
		t.Error("a support service message decoded as a device info change")
	}
}

func TestDevInfoChangeMissingParameter(t *testing.T) {
	for _, tt := range []struct {
		name    string
		payload string
	}{
		{"absent", `{"MODULE":"DEVEMM","OPERATION":"DEVINFOCHANGEUPLOAD"}`},
		{"null", `{"MODULE":"DEVEMM","OPERATION":"DEVINFOCHANGEUPLOAD","PARAMETER":null}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, err := n9m.Parse([]byte(tt.payload))
			if err != nil {
				t.Fatal(err)
			}
			if change, err := m.DevInfoChange(); err == nil {
				t.Errorf("accepted %v", change)
			}
		})
	}
}
