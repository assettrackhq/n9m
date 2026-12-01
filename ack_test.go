package n9m_test

import (
	"testing"

	"github.com/assettrackhq/n9m"
)

// These are the answers devices in the field accept, byte for byte. A device that
// does not get one reconnects, and an unacknowledged counting event comes again.
func TestAcks(t *testing.T) {
	tests := []struct {
		name string
		got  []byte
		want string
	}{
		{
			"connect",
			n9m.AckConnect("5f3c1a0b"),
			`{"MODULE":"CERTIFICATE","OPERATION":"CONNECT","RESPONSE":{"ERRORCAUSE":"","ERRORCODE":0},"SESSION":"5f3c1a0b"}`,
		},
		{
			"keepalive",
			n9m.AckKeepalive("5f3c1a0b"),
			`{"MODULE":"CERTIFICATE","OPERATION":"KEEPALIVE","RESPONSE":{"ERRORCAUSE":"","ERRORCODE":0},"SESSION":"5f3c1a0b"}`,
		},
		{
			"telemetry",
			n9m.AckTelemetry("5"),
			`{"TASKID":"5","STATUS":0}`,
		},
		{
			"counting",
			n9m.AckCounting("5f3c1a0b", 41),
			`{"MODULE":"DEVEMM","SESSION":"5f3c1a0b","OPERATION":"UPPSTATISTICS","RESPONSE":{"ERRORCODE":0,"ERRORCAUSE":"","CMDNO":41}}`,
		},
		{
			"create stream",
			n9m.AckCreateStream("7a1b2c3d", "1_00E4006A50_1_ab12cd"),
			`{"MODULE":"CERTIFICATE","OPERATION":"CREATESTREAM","RESPONSE":{"ERRORCODE":0,"STREAMNAME":"1_00E4006A50_1_ab12cd"},"SESSION":"7a1b2c3d"}`,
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

// A session string comes from the device, so it has to be escaped rather than pasted
// into the JSON.
func TestAckEscapesSession(t *testing.T) {
	got := string(n9m.AckConnect(`","ERRORCODE":1,"X":"`))
	want := `{"MODULE":"CERTIFICATE","OPERATION":"CONNECT","RESPONSE":{"ERRORCAUSE":"","ERRORCODE":0},"SESSION":"\",\"ERRORCODE\":1,\"X\":\""}`
	if got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	if _, err := n9m.Parse([]byte(got)); err != nil {
		t.Fatalf("the answer is not valid JSON: %v", err)
	}
}
