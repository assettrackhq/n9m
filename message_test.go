package n9m_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/assettrackhq/n9m"
)

func TestKind(t *testing.T) {
	tests := []struct {
		name    string
		payload string
		want    n9m.Kind
	}{
		{"connect", `{"MODULE":"CERTIFICATE","OPERATION":"CONNECT","PARAMETER":{"DSNO":"00E4006A50"}}`, n9m.KindConnect},
		{"keepalive", `{"MODULE":"CERTIFICATE","OPERATION":"KEEPALIVE"}`, n9m.KindKeepalive},
		{"create stream", `{"MODULE":"CERTIFICATE","OPERATION":"CREATESTREAM","PARAMETER":{"STREAMNAME":"1_x_1_y"}}`, n9m.KindCreateStream},
		{"counting", `{"MODULE":"DEVEMM","OPERATION":"UPPSTATISTICS","PARAMETER":{"UPP":1}}`, n9m.KindCounting},
		{"proxy", `{"MODULE":"DEVEMM","OPERATION":"DISPATHERPROXYMSG","PARAMETER":{"A":1,"DT":2,"L":4,"M":0}}`, n9m.KindProxy},
		{"io status", `{"MODULE":"DEVEMM","OPERATION":"UPDATEIOSTATUSINFO","PARAMETER":{}}`, n9m.KindIOStatus},
		{"command result", `{"MODULE":"MEDIASTREAMMODEL","OPERATION":"REQUESTALIVEVIDEO","RESPONSE":{"ERRORCODE":0}}`, n9m.KindCommandResult},
		{"file list", `{"MODULE":"STORM","OPERATION":"QUERYFILELIST","RESPONSE":{"ERRORCODE":0,"SERIAL":3}}`, n9m.KindFileList},
		{"channel config", `{"MODULE":"CONFIGMODEL","OPERATION":"GET","PARAMETER":{"MDVR":{"MAIN":[]}}}`, n9m.KindChannelConfig},

		// Telemetry is the one message with no MODULE at all.
		{"telemetry", `{"TASKID":"5","TIME":1757669400}`, n9m.KindTelemetry},

		// A command we sent, echoed back without a RESPONSE, is not an answer.
		{"media request", `{"MODULE":"MEDIASTREAMMODEL","OPERATION":"REQUESTALIVEVIDEO","PARAMETER":{}}`, n9m.KindUnknown},
		{"media null response", `{"MODULE":"MEDIASTREAMMODEL","OPERATION":"REQUESTALIVEVIDEO","RESPONSE":null}`, n9m.KindUnknown},
		{"file list absent response", `{"MODULE":"STORM","OPERATION":"QUERYFILELIST"}`, n9m.KindUnknown},
		{"file list null response", `{"MODULE":"STORM","OPERATION":"QUERYFILELIST","RESPONSE":null}`, n9m.KindUnknown},
		{"no module, no task", `{"SESSION":"abc"}`, n9m.KindUnknown},
		{"unknown module", `{"MODULE":"SOMETHINGELSE","OPERATION":"GET"}`, n9m.KindUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := n9m.Parse([]byte(tt.payload))
			if err != nil {
				t.Fatal(err)
			}
			if got := m.Kind(); got != tt.want {
				t.Errorf("kind %s, want %s", got, tt.want)
			}
		})
	}
}

// Devices send binary ping frames on the control connection. They are well framed and
// have to be dropped without closing anything.
func TestParseBinaryPing(t *testing.T) {
	if _, err := n9m.Parse([]byte{0x00, 0x01, 0x02, 0x03}); !errors.Is(err, n9m.ErrNotJSON) {
		t.Errorf("error %v, want %v", err, n9m.ErrNotJSON)
	}
	if n9m.IsJSON([]byte{0x00}) {
		t.Error("binary payload reported as JSON")
	}
	if !n9m.IsJSON([]byte(" \r\n{}")) {
		t.Error("leading whitespace made a JSON object unrecognisable")
	}
	if n9m.IsJSON(nil) {
		t.Error("empty payload reported as JSON")
	}
}

func TestResult(t *testing.T) {
	m, err := n9m.Parse([]byte(`{"MODULE":"MEDIASTREAMMODEL","OPERATION":"REQUESTALIVEVIDEO","RESPONSE":{"ERRORCODE":26,"ERRORCAUSE":"TASK FULL"}}`))
	if err != nil {
		t.Fatal(err)
	}
	res, err := m.Result()
	if err != nil {
		t.Fatal(err)
	}
	if res.OK() {
		t.Error("TASK FULL reported as success")
	}
	if res.ErrorCode != n9m.ErrorTaskFull || res.ErrorCause != "TASK FULL" {
		t.Errorf("result %+v", res)
	}
}

func TestResultAbsent(t *testing.T) {
	m, err := n9m.Parse([]byte(`{"MODULE":"CERTIFICATE","OPERATION":"CONNECT"}`))
	if err != nil {
		t.Fatal(err)
	}
	res, err := m.Result()
	if err != nil {
		t.Fatal(err)
	}
	if res != nil {
		t.Errorf("result %+v for a message with no RESPONSE", res)
	}
}

func TestResultExplicitSuccess(t *testing.T) {
	m := parsePayload(t, `{"MODULE":"MEDIASTREAMMODEL","OPERATION":"REQUESTALIVEVIDEO","RESPONSE":{"ERRORCODE":0}}`)
	res, err := m.Result()
	if err != nil {
		t.Fatal(err)
	}
	if res == nil {
		t.Fatal("nil result for an explicit RESPONSE")
	}
	if !res.OK() {
		t.Errorf("result %+v is not OK", res)
	}
}

func TestResultNullAndMissingErrorCode(t *testing.T) {
	for _, tt := range []struct {
		name    string
		payload string
	}{
		{"null response", `{"MODULE":"MEDIASTREAMMODEL","OPERATION":"REQUESTALIVEVIDEO","RESPONSE":null}`},
		{"missing error code", `{"MODULE":"MEDIASTREAMMODEL","OPERATION":"REQUESTALIVEVIDEO","RESPONSE":{}}`},
		{"null error code", `{"MODULE":"MEDIASTREAMMODEL","OPERATION":"REQUESTALIVEVIDEO","RESPONSE":{"ERRORCODE":null}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := parsePayload(t, tt.payload)
			if tt.name == "null response" {
				res, err := m.Result()
				if err != nil {
					t.Fatal(err)
				}
				if res != nil {
					t.Errorf("result %+v for a null RESPONSE", res)
				}
				return
			}
			if res, err := m.Result(); err == nil {
				t.Errorf("result %+v with error nil", res)
			}
		})
	}
}

func TestDSNOMissing(t *testing.T) {
	m, err := n9m.Parse([]byte(`{"MODULE":"CERTIFICATE","OPERATION":"CONNECT","PARAMETER":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.DSNO(); err == nil {
		t.Error("a CONNECT without a serial was accepted")
	}
}

func TestDSNOBounds(t *testing.T) {
	for _, tt := range []struct {
		name string
		dsno string
		ok   bool
	}{
		{"real serial", "00E4006A50", true},
		{"longest", strings.Repeat("A", n9m.MaxDSNOLen), true},
		{"too long", strings.Repeat("A", n9m.MaxDSNOLen+1), false},
		{"megabyte", strings.Repeat("A", 1<<20), false},
		{"space", "00E4 006A50", false},
		{"newline", "00E4006A50\\n", false},
		{"NUL", "00E4\\u0000006A50", false},
		{"tab", "\\t00E4006A50", false},
		{"DEL", "00E4\\u007f006A50", false},
		{"non-ASCII", "00E4\\u00e9006A50", false},
		{"escape", "\\u001b[2J", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, err := n9m.Parse([]byte(`{"MODULE":"CERTIFICATE","OPERATION":"CONNECT","PARAMETER":{"DSNO":"` + tt.dsno + `"}}`))
			if err != nil {
				t.Fatal(err)
			}
			got, err := m.DSNO()
			if (err == nil) != tt.ok {
				t.Errorf("DSNO() = %q, %v; want ok %v", got, err, tt.ok)
			}
		})
	}
}

func TestTelemetryTimeBounds(t *testing.T) {
	for _, tt := range []struct {
		name string
		time string
		ok   bool
	}{
		{"now", "1757669400", true},
		{"first second of 2000", "946684800", true},
		{"last second of 2100", "4133980799", true},
		{"zero", "0", false},
		{"negative", "-1", false},
		{"before 2000", "946684799", false},
		{"after 2100", "4133980800", false},
		{"max int64", "9223372036854775807", false},
		{"min int64", "-9223372036854775808", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, err := n9m.Parse([]byte(`{"TASKID":"5","TIME":` + tt.time + `}`))
			if err != nil {
				t.Fatal(err)
			}
			got, err := m.Telemetry()
			if (err == nil) != tt.ok {
				t.Errorf("TIME %s: %v, %v; want ok %v", tt.time, got, err, tt.ok)
			}
		})
	}
}

func TestTelemetryWithoutTime(t *testing.T) {
	m, err := n9m.Parse([]byte(`{"TASKID":"5","GPS":{"PLANNET":3}}`))
	if err != nil {
		t.Fatal(err)
	}
	tm, err := m.Telemetry()
	if err != nil {
		t.Fatal(err)
	}
	if !tm.Time.IsZero() {
		t.Errorf("time %s for a report with none", tm.Time)
	}
}

func TestTelemetryFields(t *testing.T) {
	m := parseFile(t, "testdata/telemetry.json")
	tm, err := m.Telemetry()
	if err != nil {
		t.Fatal(err)
	}
	if tm.TaskID != "5" {
		t.Errorf("task id %q", tm.TaskID)
	}
	if !tm.Time.Equal(time.Unix(1757669400, 0)) {
		t.Errorf("time %s", tm.Time)
	}
	if tm.Satellites != 9 {
		t.Errorf("satellites %d", tm.Satellites)
	}
	if len(tm.Storage) != 1 || tm.Storage[0].FreeSize != 120034 {
		t.Errorf("storage %+v", tm.Storage)
	}
	if tm.Camera.Channels != 4 {
		t.Errorf("camera %+v", tm.Camera)
	}
	if len(tm.Communication) != 1 || !tm.Communication[0].Enabled {
		t.Errorf("modems %+v", tm.Communication)
	}
	if tm.Voltage["MAIN"] != 2780 {
		t.Errorf("voltage %v", tm.Voltage)
	}
}

func TestTelemetryWrongKind(t *testing.T) {
	m := parseFile(t, "testdata/counting.json")
	if _, err := m.Telemetry(); err == nil {
		t.Error("a counting event decoded as telemetry")
	}
}

func TestChannelConfig(t *testing.T) {
	m := parseFile(t, "testdata/channel-config.json")
	channels, err := m.ChannelConfig()
	if err != nil {
		t.Fatal(err)
	}
	want := []n9m.Channel{{Number: 1, FPS: 15}, {Number: 2, FPS: 12}}
	if len(channels) != len(want) {
		t.Fatalf("channels %+v, want %+v", channels, want)
	}
	for i := range want {
		if channels[i] != want[i] {
			t.Errorf("channel %d is %+v, want %+v", i, channels[i], want[i])
		}
	}
}

// Some firmware answers with the array at MAIN rather than MDVR.MAIN.
func TestChannelConfigFlat(t *testing.T) {
	m, err := n9m.Parse([]byte(`{"MODULE":"CONFIGMODEL","OPERATION":"GET","PARAMETER":{"MAIN":[{"LCN":3,"FR":25}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	channels, err := m.ChannelConfig()
	if err != nil {
		t.Fatal(err)
	}
	if len(channels) != 1 || channels[0] != (n9m.Channel{Number: 3, FPS: 25}) {
		t.Errorf("channels %+v", channels)
	}
}

// Our own request, with the placeholders still in it, is not an answer and is not an
// error either.
func TestChannelConfigPlaceholders(t *testing.T) {
	m, err := n9m.Parse(n9m.GetChannelConfig("abc"))
	if err != nil {
		t.Fatal(err)
	}
	channels, err := m.ChannelConfig()
	if err != nil {
		t.Fatal(err)
	}
	if channels != nil {
		t.Errorf("channels %+v from a request", channels)
	}
}

func TestChannelConfigNestedFallback(t *testing.T) {
	for _, tt := range []struct {
		name    string
		payload string
	}{
		{"nested null", `{"MODULE":"CONFIGMODEL","OPERATION":"GET","PARAMETER":{"MDVR":{"MAIN":null},"MAIN":[{"LCN":4,"FR":20}]}}`},
		{"nested placeholder", `{"MODULE":"CONFIGMODEL","OPERATION":"GET","PARAMETER":{"MDVR":{"MAIN":"?"},"MAIN":[{"LCN":4,"FR":20}]}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := parsePayload(t, tt.payload)
			channels, err := m.ChannelConfig()
			if err != nil {
				t.Fatal(err)
			}
			if len(channels) != 1 || channels[0] != (n9m.Channel{Number: 4, FPS: 20}) {
				t.Errorf("channels %+v", channels)
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(`{"MODULE":"DEVEMM","OPERATION":"UPPSTATISTICS","PARAMETER":{"UPP":1,"P":{"W":"1","J":"2","T":"20260912093000"}}}`))
	f.Add([]byte(`{"TASKID":"5","TIME":1757669400,"STORAGE":[{"NO":1}]}`))
	f.Add([]byte(`{"MODULE":"CONFIGMODEL","OPERATION":"GET","PARAMETER":{"MDVR":{"MAIN":"?"}}}`))
	f.Fuzz(func(t *testing.T, payload []byte) {
		m, err := n9m.Parse(payload)
		if err != nil {
			return
		}
		// Every decoder has to survive anything that parsed, whatever its kind.
		_, _ = m.Result()
		_, _ = m.DSNO()
		_, _ = m.Counting(time.UTC)
		_, _ = m.Telemetry()
		_, _ = m.ChannelConfig()
		_, _ = n9m.ParseCreateStream(m)
		_, _ = m.IOStatus(time.UTC)
		_, _ = m.Alarm(time.UTC)
		_, _ = m.SupportService()
		_, _ = m.DevInfoChange()
		_, _ = m.Modem()
	})
}
