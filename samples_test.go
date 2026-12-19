package n9m_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/assettrackhq/n9m"
)

// Every sample under testdata has to classify as the kind its name says, and the
// decoder for that kind has to accept it.
func TestSamples(t *testing.T) {
	want := map[string]n9m.Kind{
		"connect.json":        n9m.KindConnect,
		"keepalive.json":      n9m.KindKeepalive,
		"counting.json":       n9m.KindCounting,
		"telemetry.json":      n9m.KindTelemetry,
		"channel-config.json": n9m.KindChannelConfig,
		"create-stream.json":  n9m.KindCreateStream,
		"task-full.json":      n9m.KindCommandResult,
		"file-list.json":      n9m.KindFileList,
	}

	files, err := filepath.Glob("testdata/*.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(want) {
		t.Fatalf("testdata holds %d samples, the table has %d", len(files), len(want))
	}

	for _, file := range files {
		name := filepath.Base(file)
		t.Run(name, func(t *testing.T) {
			payload, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			payload = bytes.TrimRight(payload, "\n")

			// A sample has to survive the frame layer first.
			frame, err := n9m.AppendFrame(nil, payload)
			if err != nil {
				t.Fatal(err)
			}
			framed, n, err := n9m.ParseFrame(frame)
			if err != nil {
				t.Fatal(err)
			}
			if n != len(frame) {
				t.Errorf("frame length %d, want %d", n, len(frame))
			}

			m, err := n9m.Parse(framed)
			if err != nil {
				t.Fatal(err)
			}
			if got := m.Kind(); got != want[name] {
				t.Fatalf("kind %s, want %s", got, want[name])
			}

			switch m.Kind() {
			case n9m.KindConnect, n9m.KindKeepalive:
				dsno, err := m.DSNO()
				if err != nil {
					t.Fatal(err)
				}
				if dsno == "" {
					t.Error("no serial")
				}
			case n9m.KindCounting:
				if _, err := m.Counting(nil); err != nil {
					t.Fatal(err)
				}
			case n9m.KindTelemetry:
				if _, err := m.Telemetry(); err != nil {
					t.Fatal(err)
				}
			case n9m.KindChannelConfig:
				channels, err := m.ChannelConfig()
				if err != nil {
					t.Fatal(err)
				}
				if len(channels) == 0 {
					t.Error("no channels")
				}
			case n9m.KindCreateStream:
				if _, err := n9m.ParseCreateStream(m); err != nil {
					t.Fatal(err)
				}
			case n9m.KindCommandResult, n9m.KindFileList:
				if _, err := m.Result(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

// Every AD Plus 2.0 sample classifies as the kind its name starts with, and its decoder
// accepts it. A sample whose name matches no prefix fails, so none goes unclassified.
func TestAdPlus2Samples(t *testing.T) {
	prefixes := []struct {
		prefix string
		kind   n9m.Kind
	}{
		{"connect", n9m.KindConnect},
		{"keepalive", n9m.KindKeepalive},
		{"support-service", n9m.KindSupportService},
		{"dev-info-change", n9m.KindDevInfoChange},
		{"io-status", n9m.KindIOStatus},
		{"alarm-", n9m.KindAlarm},
		{"telemetry-", n9m.KindTelemetry},
	}
	files, err := filepath.Glob("testdata/adplus2/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no samples: %v", err)
	}
	for _, file := range files {
		name := filepath.Base(file)
		t.Run(name, func(t *testing.T) {
			payload, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			m, err := n9m.Parse(bytes.TrimRight(payload, "\n"))
			if err != nil {
				t.Fatal(err)
			}
			want := n9m.KindUnknown
			for _, p := range prefixes {
				if strings.HasPrefix(name, p.prefix) {
					want = p.kind
				}
			}
			if want == n9m.KindUnknown || m.Kind() != want {
				t.Fatalf("kind %s, want %s", m.Kind(), want)
			}
			switch want {
			case n9m.KindConnect:
				_, err = m.ConnectInfo()
			case n9m.KindSupportService:
				_, err = m.SupportService()
			case n9m.KindDevInfoChange:
				_, err = m.DevInfoChange()
			case n9m.KindIOStatus:
				_, err = m.IOStatus(nil)
			case n9m.KindAlarm:
				_, err = m.Alarm(nil)
			case n9m.KindTelemetry:
				_, err = m.Telemetry()
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// The other model's samples under testdata/mdvr classify as the kind their names
// start with, and the decoders for those kinds accept them.
func TestMdvrSamples(t *testing.T) {
	prefixes := []struct {
		prefix string
		kind   n9m.Kind
	}{
		{"io-status-info", n9m.KindIOStatus},
		{"dev-info-change", n9m.KindDevInfoChange},
	}
	files, err := filepath.Glob("testdata/mdvr/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no samples: %v", err)
	}
	for _, file := range files {
		name := filepath.Base(file)
		t.Run(name, func(t *testing.T) {
			payload, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			m, err := n9m.Parse(bytes.TrimRight(payload, "\n"))
			if err != nil {
				t.Fatal(err)
			}
			want := n9m.KindUnknown
			for _, p := range prefixes {
				if strings.HasPrefix(name, p.prefix) {
					want = p.kind
				}
			}
			if want == n9m.KindUnknown || m.Kind() != want {
				t.Fatalf("kind %s, want %s", m.Kind(), want)
			}
			switch want {
			case n9m.KindIOStatus:
				status, err := m.IOStatus(nil)
				if err != nil {
					t.Fatal(err)
				}
				if len(status.Inputs) == 0 {
					t.Error("no inputs")
				}
				if status.Time.IsZero() {
					t.Error("no time")
				}
			case n9m.KindDevInfoChange:
				if _, err := m.DevInfoChange(); err != nil {
					t.Fatal(err)
				}
				modem, err := m.Modem()
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(name, "-wlm") && modem == nil {
					t.Error("no modem")
				}
			}
		})
	}
}
