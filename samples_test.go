package n9m_test

import (
	"bytes"
	"os"
	"path/filepath"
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
