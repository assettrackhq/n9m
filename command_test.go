package n9m_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/assettrackhq/n9m"
)

// The strings below are what devices were observed to accept. Field order is part of
// it: nothing says the firmware's parser is order-independent, and these worked.
func TestCommands(t *testing.T) {
	live, err := n9m.RequestLive(n9m.LiveRequest{
		Session:    "5f3c1a0b",
		Channel:    2,
		Audio:      true,
		IPAndPort:  "203.0.113.10:21720",
		StreamName: "1_00E4006A50_2_ab12cd",
	})
	if err != nil {
		t.Fatal(err)
	}
	playback, err := n9m.RequestPlayback(n9m.PlaybackRequest{
		Session:    "5f3c1a0b",
		Channel:    1,
		Start:      "20260912093000",
		End:        "20260912093100",
		IPAndPort:  "203.0.113.10:21720",
		StreamName: "7_00E4006A50_1_ab12cd",
	})
	if err != nil {
		t.Fatal(err)
	}
	fileList, err := n9m.QueryFileList("5f3c1a0b", 7, n9m.ChannelMask(1), "20260912000000", "20260912235959")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		got  []byte
		want string
	}{
		{
			"live view",
			live,
			`{"MODULE":"MEDIASTREAMMODEL","OPERATION":"REQUESTALIVEVIDEO","PARAMETER":{"AUDIOVALID":2,"CHANNEL":2,"IPANDPORT":"203.0.113.10:21720","STREAMNAME":"1_00E4006A50_2_ab12cd","STREAMTYPE":0},"SESSION":"5f3c1a0b"}`,
		},
		{
			"playback",
			playback,
			`{"MODULE":"MEDIASTREAMMODEL","OPERATION":"REQUESTREMOTEPLAYBACK","PARAMETER":{"CHANNEL":1,"STARTTIME":"20260912093000","ENDTIME":"20260912093100","IPANDPORT":"203.0.113.10:21720","STREAMNAME":"7_00E4006A50_1_ab12cd","STREAMTYPE":1,"VIDEOTYPE":2,"PBST":0},"SESSION":"5f3c1a0b"}`,
		},
		{
			"stop playback",
			n9m.StopPlayback("5f3c1a0b", 1, "7_00E4006A50_1_ab12cd"),
			`{"MODULE":"MEDIASTREAMMODEL","OPERATION":"CONTROLREMOTEPLAYBACK","PARAMETER":{"CHANNEL":1,"PALYBACKCMD":0,"PT":4,"STREAMNAME":"7_00E4006A50_1_ab12cd"},"SESSION":"5f3c1a0b"}`,
		},
		{
			"calendar",
			n9m.GetCalendar("5f3c1a0b", 3, n9m.AllChannels, 780),
			`{"MODULE":"STORM","OPERATION":"GETCALENDAR","SESSION":"5f3c1a0b","PARAMETER":{"CALENDARTYPE":2,"SERIAL":3,"CHANNEL":2147483647,"TIMEZONEOFFSET":780,"STREAMTYPE":1,"FILETYPE":65535,"RFSTORAGE":0}}`,
		},
		{
			"file list",
			fileList,
			`{"MODULE":"STORM","OPERATION":"QUERYFILELIST","SESSION":"5f3c1a0b","PARAMETER":{"SERIAL":7,"STARTTIME":"20260912000000","ENDTIME":"20260912235959","CHANNEL":1,"STREAMTYPE":1,"FILETYPE":65535,"RFSTORAGE":0}}`,
		},
		{
			"channel config",
			n9m.GetChannelConfig("5f3c1a0b"),
			`{"MODULE":"CONFIGMODEL","OPERATION":"GET","PARAMETER":{"MDVR":{"TIMEP":"?","MAIN":"?","DOSD":"?"}},"SESSION":"5f3c1a0b"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if string(tt.got) != tt.want {
				t.Errorf("\n got %s\nwant %s", tt.got, tt.want)
			}
		})
	}
}

func TestRequestLiveStreamChoice(t *testing.T) {
	base := n9m.LiveRequest{
		Session:    "s",
		Channel:    1,
		IPAndPort:  "203.0.113.10:21720",
		StreamName: "1_00E4006A50_1_ab12cd",
	}
	tests := []struct {
		name   string
		req    n9m.LiveRequest
		stream string
	}{
		{"default sub", base, `"STREAMTYPE":0`},
		{"sub", func() n9m.LiveRequest { r := base; r.Stream = n9m.StreamSub; return r }(), `"STREAMTYPE":0`},
		{"main", func() n9m.LiveRequest { r := base; r.Stream = n9m.StreamMain; return r }(), `"STREAMTYPE":1`},
		{"main shorthand", func() n9m.LiveRequest { r := base; r.Main = true; return r }(), `"STREAMTYPE":1`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := n9m.RequestLive(tt.req)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(got), tt.stream) {
				t.Errorf("request %s does not contain %s", got, tt.stream)
			}
		})
	}
}

func TestRequestLiveWithoutAudio(t *testing.T) {
	got, err := n9m.RequestLive(n9m.LiveRequest{
		Session:    "s",
		Channel:    3,
		IPAndPort:  "203.0.113.10:21720",
		StreamName: "1_00E4006A50_3_ab12cd",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"MODULE":"MEDIASTREAMMODEL","OPERATION":"REQUESTALIVEVIDEO","PARAMETER":{"AUDIOVALID":0,"CHANNEL":4,"IPANDPORT":"203.0.113.10:21720","STREAMNAME":"1_00E4006A50_3_ab12cd","STREAMTYPE":0},"SESSION":"s"}`
	if string(got) != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
}

func TestCommandsRefuseIncomplete(t *testing.T) {
	if _, err := n9m.RequestLive(n9m.LiveRequest{Session: "s", IPAndPort: "h:1", StreamName: "1_x_1_y"}); !errors.Is(err, n9m.ErrCommand) {
		t.Errorf("a live request with no channel returned %v", err)
	}
	if _, err := n9m.RequestLive(n9m.LiveRequest{Session: "s", Channel: 1, StreamName: "1_x_1_y"}); !errors.Is(err, n9m.ErrCommand) {
		t.Errorf("a live request with nowhere to connect returned %v", err)
	}
	if _, err := n9m.RequestPlayback(n9m.PlaybackRequest{Session: "s", Channel: 1, Start: "20260912093000", IPAndPort: "h:1", StreamName: "7_x"}); !errors.Is(err, n9m.ErrCommand) {
		t.Errorf("a playback request with no end time returned %v", err)
	}
	if _, err := n9m.QueryFileList("s", 1, 1, "", ""); !errors.Is(err, n9m.ErrCommand) {
		t.Errorf("a file list query with no window returned %v", err)
	}
}

func TestChannelMask(t *testing.T) {
	for _, tt := range []struct {
		channel int
		want    int
	}{{0, 0}, {-1, 0}, {1, 1}, {2, 2}, {3, 4}, {4, 8}} {
		if got := n9m.ChannelMask(tt.channel); got != tt.want {
			t.Errorf("mask for channel %d is %d, want %d", tt.channel, got, tt.want)
		}
	}
}

func TestChannelMaskOverflow(t *testing.T) {
	for _, channel := range []int{strconv.IntSize, strconv.IntSize + 1} {
		if got := n9m.ChannelMask(channel); got != 0 {
			t.Errorf("mask for channel %d is %d, want 0", channel, got)
		}
	}
}

func TestRequestLiveRefusesUnrepresentableChannel(t *testing.T) {
	for _, channel := range []int{strconv.IntSize, strconv.IntSize + 1} {
		_, err := n9m.RequestLive(n9m.LiveRequest{
			Session:    "s",
			Channel:    channel,
			Audio:      true,
			IPAndPort:  "203.0.113.10:21720",
			StreamName: "1_00E4006A50_1_ab12cd",
		})
		if !errors.Is(err, n9m.ErrCommand) {
			t.Errorf("live request on channel %d returned %v, want ErrCommand", channel, err)
		}
	}
}

func TestRequestLiveAndPlaybackStreamNameKindAndPrintability(t *testing.T) {
	live := func(name string) error {
		_, err := n9m.RequestLive(n9m.LiveRequest{
			Session:    "s",
			Channel:    1,
			IPAndPort:  "203.0.113.10:21720",
			StreamName: name,
		})
		return err
	}
	playback := func(name string) error {
		_, err := n9m.RequestPlayback(n9m.PlaybackRequest{
			Session:    "s",
			Channel:    1,
			Start:      "20260912093000",
			End:        "20260912093100",
			IPAndPort:  "203.0.113.10:21720",
			StreamName: name,
		})
		return err
	}
	for _, tt := range []struct {
		name    string
		err     error
		wantErr bool
	}{
		{"live name", live("1_00E4006A50_1_ab12cd"), false},
		{"playback name", playback("7_00E4006A50_1_ab12cd"), false},
		{"swapped live name", live("7_00E4006A50_1_ab12cd"), true},
		{"swapped playback name", playback("1_00E4006A50_1_ab12cd"), true},
		{"live name with space", live("1_00E4 006A50_1_ab12cd"), true},
		{"playback name too long", playback("7_" + strings.Repeat("a", n9m.MaxStreamNameLen)), true},
	} {
		if tt.wantErr != errors.Is(tt.err, n9m.ErrCommand) {
			t.Errorf("%s returned %v, want ErrCommand=%v", tt.name, tt.err, tt.wantErr)
		}
	}
}

func TestStreamName(t *testing.T) {
	if got := n9m.StreamName(n9m.StreamLive, "00E4006A50", 1, "ab12cd"); got != "1_00E4006A50_1_ab12cd" {
		t.Errorf("live stream name %q", got)
	}
	if got := n9m.StreamName(n9m.StreamPlayback, "00E4006A50", 2, "ab12cd"); got != "7_00E4006A50_2_ab12cd" {
		t.Errorf("playback stream name %q", got)
	}
}

func TestRandomSuffix(t *testing.T) {
	seen := make(map[string]bool)
	for range 100 {
		s := n9m.RandomSuffix()
		if len(s) != 6 {
			t.Fatalf("suffix %q is %d characters", s, len(s))
		}
		seen[s] = true
	}
	if len(seen) < 90 {
		t.Errorf("100 suffixes produced only %d distinct values", len(seen))
	}
}

func TestParseCreateStream(t *testing.T) {
	name, err := n9m.ParseCreateStream(parseFile(t, "testdata/create-stream.json"))
	if err != nil {
		t.Fatal(err)
	}
	if name != "1_00E4006A50_1_ab12cd" {
		t.Errorf("stream name %q", name)
	}
}

func TestParseCreateStreamBounds(t *testing.T) {
	for _, tt := range []struct {
		name   string
		stream string
		ok     bool
	}{
		{"real name", "1_00E4006A50_1_ab12cd", true},
		{"longest", strings.Repeat("a", n9m.MaxStreamNameLen), true},
		{"too long", strings.Repeat("a", n9m.MaxStreamNameLen+1), false},
		{"megabyte", strings.Repeat("a", 1<<20), false},
		{"space", "1_00E4 006A50_1_ab12cd", false},
		{"newline", "1_x\\n_1_y", false},
		{"NUL", "1_x\\u0000_1_y", false},
		{"non-ASCII", "1_\\u00e9_1_y", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, err := n9m.Parse([]byte(`{"MODULE":"CERTIFICATE","OPERATION":"CREATESTREAM","PARAMETER":{"STREAMNAME":"` + tt.stream + `"}}`))
			if err != nil {
				t.Fatal(err)
			}
			name, err := n9m.ParseCreateStream(m)
			if (err == nil) != tt.ok {
				t.Errorf("ParseCreateStream = %q, %v; want ok %v", name, err, tt.ok)
			}
		})
	}
}

func TestParseCreateStreamWrongKind(t *testing.T) {
	if _, err := n9m.ParseCreateStream(parseFile(t, "testdata/connect.json")); err == nil {
		t.Error("a CONNECT accepted as a media handshake")
	}
}

func TestFormatTime(t *testing.T) {
	m := parseFile(t, "testdata/counting.json")
	e, err := m.Counting(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := n9m.FormatTime(e.Time); got != "20260912093000" {
		t.Errorf("round trip gave %q", got)
	}
}
