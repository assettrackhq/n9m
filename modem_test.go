package n9m_test

import (
	"strings"
	"testing"

	"github.com/assettrackhq/n9m"
)

func TestModemSamples(t *testing.T) {
	for _, tt := range []struct {
		file   string
		want   n9m.Modem
		online bool
	}{
		{
			"testdata/mdvr/dev-info-change-wlm.json",
			n9m.Modem{
				ICCID:     "8900000000000000001F",
				IMEI:      "860000000000001",
				IMSI:      "001010000000001",
				IP:        "10.0.0.2",
				Interface: "ppp0",
				RSSI:      4,
				NetType:   4,
				NetMode:   7,
				SIMs:      1,
				Enabled:   false,
				MN:        25,
				MS:        0,
				BHS:       2,
			},
			true,
		},
		{
			"testdata/mdvr/dev-info-change-wlm-down.json",
			n9m.Modem{
				ICCID:     "",
				IMEI:      "",
				IMSI:      "",
				IP:        "",
				Interface: "",
				RSSI:      0,
				NetType:   0,
				NetMode:   0,
				SIMs:      0,
				Enabled:   false,
				MN:        25,
				MS:        0,
				BHS:       6,
			},
			false,
		},
	} {
		t.Run(tt.file, func(t *testing.T) {
			m := parseFile(t, tt.file)
			if got := m.Kind(); got != n9m.KindDevInfoChange {
				t.Fatalf("kind %s, want %s", got, n9m.KindDevInfoChange)
			}
			modem, err := m.Modem()
			if err != nil {
				t.Fatal(err)
			}
			if modem == nil {
				t.Fatal("no modem")
			}
			if *modem != tt.want {
				t.Errorf("modem\n got: %+v\nwant: %+v", *modem, tt.want)
			}
			if got := modem.Online(); got != tt.online {
				t.Errorf("online %v, want %v", got, tt.online)
			}
		})
	}
}

func modemFrom(t *testing.T, parameter string) (*n9m.Modem, error) {
	t.Helper()
	m, err := n9m.Parse([]byte(`{"MODULE":"DEVEMM","OPERATION":"DEVINFOCHANGEUPLOAD","PARAMETER":` + parameter + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return m.Modem()
}

func TestModemAbsentWLM(t *testing.T) {
	modem, err := parseFile(t, "testdata/adplus2/dev-info-change.json").Modem()
	if err != nil {
		t.Fatal(err)
	}
	if modem != nil {
		t.Errorf("modem %+v for a CVSI-only report", modem)
	}

	for _, tt := range []struct {
		name    string
		payload string
	}{
		{"empty object", `{"MODULE":"DEVEMM","OPERATION":"DEVINFOCHANGEUPLOAD","PARAMETER":{}}`},
		{"null WLM", `{"MODULE":"DEVEMM","OPERATION":"DEVINFOCHANGEUPLOAD","PARAMETER":{"WLM":null}}`},
		{"absent PARAMETER", `{"MODULE":"DEVEMM","OPERATION":"DEVINFOCHANGEUPLOAD"}`},
		{"null PARAMETER", `{"MODULE":"DEVEMM","OPERATION":"DEVINFOCHANGEUPLOAD","PARAMETER":null}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, err := n9m.Parse([]byte(tt.payload))
			if err != nil {
				t.Fatal(err)
			}
			modem, err := m.Modem()
			if err != nil {
				t.Fatal(err)
			}
			if modem != nil {
				t.Errorf("modem %+v", modem)
			}
		})
	}
}

func TestModemWrongKind(t *testing.T) {
	if modem, err := parseFile(t, "testdata/adplus2/keepalive.json").Modem(); err == nil {
		t.Errorf("a keepalive decoded as a modem: %+v", modem)
	}
	if modem, err := parseFile(t, "testdata/adplus2/support-service.json").Modem(); err == nil {
		t.Errorf("a support service decoded as a modem: %+v", modem)
	}
}

func TestModemEnabledAndIP(t *testing.T) {
	modem, err := modemFrom(t, `{"WLM":{"EN":1,"IP":"2001:db8::1","NN":"eth0"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if !modem.Enabled {
		t.Error("EN 1 decoded as disabled")
	}
	if !modem.Online() {
		t.Error("IPv6 IP reported offline")
	}
	if modem.IP != "2001:db8::1" || modem.Interface != "eth0" {
		t.Errorf("modem %+v", modem)
	}

	modem, err = modemFrom(t, `{"WLM":{}}`)
	if err != nil {
		t.Fatal(err)
	}
	if modem == nil {
		t.Fatal("an empty WLM decoded as absent")
	}
	if modem.Online() || modem.Enabled {
		t.Errorf("empty WLM online or enabled: %+v", modem)
	}
}

func TestModemRejectsBadInput(t *testing.T) {
	for _, tt := range []struct{ name, parameter string }{
		{"WLM number", `{"WLM":1}`},
		{"WLM array", `{"WLM":[]}`},
		{"WLM string", `{"WLM":"x"}`},
		{"ICCID with newline", `{"WLM":{"ICCID":"890\n000"}}`},
		{"ICCID too long", `{"WLM":{"ICCID":"` + strings.Repeat("8", 33) + `"}}`},
		{"IMEI with NUL", `{"WLM":{"IMEI":"860\u000000"}}`},
		{"IMEI too long", `{"WLM":{"IMEI":"` + strings.Repeat("8", 33) + `"}}`},
		{"IMSI with space", `{"WLM":{"IMSI":"001 010"}}`},
		{"IMSI too long", `{"WLM":{"IMSI":"` + strings.Repeat("8", 33) + `"}}`},
		{"IP not an address", `{"WLM":{"IP":"999.1.1.1"}}`},
		{"IP incomplete", `{"WLM":{"IP":"10.0.0"}}`},
		{"IP with newline", `{"WLM":{"IP":"10.0.0.2\n"}}`},
		{"IP too long", `{"WLM":{"IP":"` + strings.Repeat("A", 65) + `"}}`},
		{"NN with space", `{"WLM":{"NN":"ppp 0"}}`},
		{"NN escape", `{"WLM":{"NN":"ppp0\u001b"}}`},
		{"NN too long", `{"WLM":{"NN":"` + strings.Repeat("A", 65) + `"}}`},
		{"negative RSSI", `{"WLM":{"RSSI":-1}}`},
		{"negative NT", `{"WLM":{"NT":-1}}`},
		{"negative NM", `{"WLM":{"NM":-1}}`},
		{"negative SIMS", `{"WLM":{"SIMS":-1}}`},
		{"negative EN", `{"WLM":{"EN":-1}}`},
		{"negative MN", `{"WLM":{"MN":-1}}`},
		{"negative MS", `{"WLM":{"MS":-1}}`},
		{"negative BHS", `{"WLM":{"BHS":-1}}`},
		{"fractional NT", `{"WLM":{"NT":1.5}}`},
		{"string NN value", `{"WLM":{"NN":7}}`},
		{"string NT value", `{"WLM":{"NT":"4"}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if modem, err := modemFrom(t, tt.parameter); err == nil {
				t.Errorf("accepted %+v", modem)
			} else if !strings.HasPrefix(err.Error(), "n9m: ") {
				t.Errorf("error %q is not prefixed n9m: ", err)
			}
		})
	}
}
