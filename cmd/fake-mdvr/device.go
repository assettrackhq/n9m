package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net"
	"sync"
	"time"

	"github.com/assettrackhq/n9m"
)

type device struct {
	cfg     config
	session string

	conn net.Conn

	cmdNo   int
	taskID  int
	unacked []pending

	mu         sync.Mutex
	mediaBusy  bool
	slotBurned bool
}

// A pending counting event is one the server has not acknowledged. A real device keeps
// these and sends them again, byte for byte, on its next connection.
type pending struct {
	cmdNo   int
	payload []byte
}

func newDevice(cfg config) *device {
	return &device{cfg: cfg, session: randomSession()}
}

func (d *device) run() error {
	conn, err := net.Dial("tcp", d.cfg.server)
	if err != nil {
		return err
	}
	defer conn.Close()
	d.conn = conn
	log.Printf("connected to %s", d.cfg.server)

	if err := d.send(d.connect()); err != nil {
		return err
	}
	if d.cfg.resend {
		for _, p := range d.unacked {
			log.Printf("resending counting event %d", p.cmdNo)
			if err := d.send(p.payload); err != nil {
				return err
			}
		}
	}

	frames, errc := readFrames(conn)
	keepalive := ticker(d.cfg.keepalive)
	telemetry := ticker(d.cfg.telemetry)
	counting := ticker(d.cfg.counting)

	for {
		select {
		case payload := <-frames:
			if err := d.handle(payload); err != nil {
				return err
			}
		case err := <-errc:
			return err
		case <-keepalive:
			if err := d.send(d.keepalive()); err != nil {
				return err
			}
		case <-telemetry:
			if err := d.send(d.telemetry()); err != nil {
				return err
			}
		case <-counting:
			payload := d.counting()
			d.unacked = append(d.unacked, pending{cmdNo: d.cmdNo, payload: payload})
			if err := d.send(payload); err != nil {
				return err
			}
		}
	}
}

func (d *device) handle(payload []byte) error {
	m, err := n9m.Parse(payload)
	if errors.Is(err, n9m.ErrNotJSON) {
		log.Printf("ignoring a non-JSON frame of %d bytes", len(payload))
		return nil
	}
	if err != nil {
		log.Printf("undecodable frame: %v", err)
		return nil
	}

	switch m.Operation {
	case n9m.OpConnect, n9m.OpKeepalive:
		log.Printf("%s acknowledged", m.Operation)
	case n9m.OpUppStatistics:
		res, err := m.Result()
		if err != nil || res == nil {
			return nil
		}
		d.ackCounting(res.CmdNo)
	case n9m.OpGet:
		log.Print("configuration asked for")
		return d.send(d.channelConfig(m.Session))
	case n9m.OpGetCalendar, n9m.OpQueryFileList:
		return d.sendRecordings(m)
	case n9m.OpRequestAliveVideo:
		return d.video(m, n9m.StreamLive)
	case n9m.OpRequestRemotePlayback:
		return d.video(m, n9m.StreamPlayback)
	case n9m.OpControlRemotePlayback:
		log.Print("playback stop asked for")
	default:
		if m.Kind() == n9m.KindTelemetry {
			log.Print("telemetry acknowledged")
			return nil
		}
		log.Printf("nothing to do with %s/%s", m.Module, m.Operation)
	}
	return nil
}

func (d *device) ackCounting(cmdNo int) {
	for i, p := range d.unacked {
		if p.cmdNo == cmdNo {
			d.unacked = append(d.unacked[:i], d.unacked[i+1:]...)
			log.Printf("counting event %d acknowledged", cmdNo)
			return
		}
	}
	log.Printf("counting event %d acknowledged, but nothing was waiting for it", cmdNo)
}

// video answers a video request and, if it accepted it, opens the media connection the
// server asked for.
func (d *device) video(m *n9m.Message, kind n9m.StreamKind) error {
	var p struct {
		Channel    int    `json:"CHANNEL"`
		IPAndPort  string `json:"IPANDPORT"`
		StreamName string `json:"STREAMNAME"`
		StartTime  string `json:"STARTTIME"`
		EndTime    string `json:"ENDTIME"`
	}
	if err := json.Unmarshal(m.Parameter, &p); err != nil {
		log.Printf("undecodable video request: %v", err)
		return nil
	}

	if reason, busy := d.claimSlot(); busy {
		log.Printf("refusing %s: %s", m.Operation, reason)
		return d.send(mediaResult(m, n9m.ErrorTaskFull, "TASK FULL"))
	}
	if err := d.send(mediaResult(m, n9m.ErrorNone, "")); err != nil {
		d.releaseSlot()
		return err
	}

	pictures := 0
	if kind == n9m.StreamPlayback {
		// The device ignores the end time it was given and streams well past it.
		asked := playbackWindow(p.StartTime, p.EndTime)
		pictures = int(2 * asked.Seconds() * d.cfg.fps)
	}
	go func() {
		defer d.releaseSlot()
		if err := d.stream(p.IPAndPort, p.StreamName, kind, pictures); err != nil {
			log.Printf("media connection: %v", err)
		}
	}()
	return nil
}

// claimSlot takes the single media task slot a device has. A stream that is still
// running, or a slot burned by one that was not shut down properly, means every later
// request is refused until the device reboots.
func (d *device) claimSlot() (string, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.cfg.taskFull:
		return "task full on every request", true
	case d.slotBurned:
		return "the media task slot is stuck until a reboot", true
	case d.mediaBusy:
		return "a stream is already running", true
	}
	d.mediaBusy = true
	return "", false
}

func (d *device) releaseSlot() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mediaBusy = false
	if d.cfg.stuckSlot {
		d.slotBurned = true
		log.Print("the media task slot stays taken")
	}
}

func (d *device) send(payload []byte) error {
	frame, err := n9m.AppendFrame(nil, payload)
	if err != nil {
		return err
	}
	_, err = d.conn.Write(frame)
	return err
}

// readFrames hands whole frames to the control loop. Payloads are copied because the
// reader reuses its buffer.
func readFrames(conn net.Conn) (<-chan []byte, <-chan error) {
	frames := make(chan []byte)
	errc := make(chan error, 1)
	go func() {
		fr := n9m.NewFrameReader(conn)
		for {
			payload, err := fr.Next()
			if err != nil {
				if errors.Is(err, io.EOF) {
					err = errors.New("the server closed the connection")
				}
				errc <- err
				return
			}
			frames <- append([]byte(nil), payload...)
		}
	}()
	return frames, errc
}

func ticker(every time.Duration) <-chan time.Time {
	if every <= 0 {
		return nil // a nil channel blocks forever, which is what "never" means here
	}
	return time.NewTicker(every).C
}

func (d *device) connect() []byte {
	return mustJSON(map[string]any{
		"MODULE":    n9m.ModuleCertificate,
		"OPERATION": n9m.OpConnect,
		"PARAMETER": map[string]any{"DSNO": d.cfg.dsno},
		"SESSION":   d.session,
	})
}

func (d *device) keepalive() []byte {
	return mustJSON(map[string]any{
		"MODULE":    n9m.ModuleCertificate,
		"OPERATION": n9m.OpKeepalive,
		"PARAMETER": map[string]any{"DSNO": d.cfg.dsno},
		"SESSION":   d.session,
	})
}

func (d *device) counting() []byte {
	d.cmdNo++
	on := rand.IntN(4)
	off := rand.IntN(3)
	door := 1 + rand.IntN(max(d.cfg.doors, 1))
	now := time.Now()
	log.Printf("counting event %d: %d on, %d off at door %d", d.cmdNo, on, off, door)
	return mustJSON(map[string]any{
		"MODULE":    n9m.ModuleDevEmm,
		"OPERATION": n9m.OpUppStatistics,
		"PARAMETER": map[string]any{
			"CMDNO":  d.cmdNo,
			"UPP":    on,
			"DOWNP":  off,
			"DOORID": door,
			"P": map[string]any{
				"W": fmt.Sprintf("%.5f", 6.26577+rand.Float64()/1000),
				"J": fmt.Sprintf("%.5f", -75.54688+rand.Float64()/1000),
				"T": n9m.FormatTime(now),
			},
		},
		"SESSION": d.session,
	})
}

func (d *device) telemetry() []byte {
	d.taskID++
	return mustJSON(map[string]any{
		"TASKID":  fmt.Sprint(d.taskID),
		"TIME":    time.Now().Unix(),
		"GPS":     map[string]any{"PLANNET": 7 + rand.IntN(5)},
		"STORAGE": []any{map[string]any{"NO": 1, "FREESIZE": 120034, "STATUS": 1, "SURPLUSTIME": 430}},
		"CAMERA":  map[string]any{"CHN": d.cfg.channels, "STATUS": 1},
		"RECORD":  []any{map[string]any{"GROUP": 1, "STATUS": 1}},
		"TEMP":    map[string]any{"MDVR": 40 + rand.IntN(6)},
		"VOLTAGE": map[string]any{"MAIN": 2780},
		"DEVSTATUS": []any{
			map[string]any{"TYPE": 1, "ADDR": 1, "STATUS": 1},
		},
		"COMMUNICATION": []any{map[string]any{"NO": 1, "EN": 1, "ICCID": "89860000000000000000"}},
	})
}

// channelConfig answers inside PARAMETER, where the placeholders were, which is what
// the firmware does.
func (d *device) channelConfig(session string) []byte {
	main := make([]any, 0, d.cfg.channels)
	for i := 1; i <= d.cfg.channels; i++ {
		main = append(main, map[string]any{"LCN": i, "FR": d.cfg.fps})
	}
	return mustJSON(map[string]any{
		"MODULE":    n9m.ModuleConfig,
		"OPERATION": n9m.OpGet,
		"PARAMETER": map[string]any{
			"MDVR": map[string]any{
				"TIMEP": map[string]any{"TZ": -5},
				"MAIN":  main,
				"DOSD":  []any{},
			},
		},
		"SESSION": session,
	})
}

// sendRecordings answers a STORM query with one segment that starts on a whole minute,
// because playback only works on a real segment boundary.
func (d *device) sendRecordings(m *n9m.Message) error {
	var p struct {
		Serial int `json:"SERIAL"`
	}
	_ = json.Unmarshal(m.Parameter, &p)
	start := time.Now().Add(-time.Hour).Truncate(time.Minute)
	return d.send(mustJSON(map[string]any{
		"MODULE":    n9m.ModuleStorm,
		"OPERATION": m.Operation,
		"SESSION":   m.Session,
		"RESPONSE": map[string]any{
			"ERRORCODE":  n9m.ErrorNone,
			"ERRORCAUSE": "",
			"SERIAL":     p.Serial,
			"FILELIST": []any{map[string]any{
				"CHANNEL":   1,
				"STARTTIME": n9m.FormatTime(start),
				"ENDTIME":   n9m.FormatTime(start.Add(time.Minute)),
				"FILETYPE":  1,
			}},
		},
	}))
}

func mediaResult(m *n9m.Message, code int, cause string) []byte {
	return mustJSON(map[string]any{
		"MODULE":    n9m.ModuleMediaStream,
		"OPERATION": m.Operation,
		"RESPONSE":  map[string]any{"ERRORCODE": code, "ERRORCAUSE": cause},
		"SESSION":   m.Session,
	})
}

func playbackWindow(start, end string) time.Duration {
	from, err1 := n9m.ParseTime(start, time.UTC)
	to, err2 := n9m.ParseTime(end, time.UTC)
	if err1 != nil || err2 != nil || !to.After(from) {
		return 10 * time.Second
	}
	return to.Sub(from)
}

func randomSession() string {
	return fmt.Sprintf("%016x%016x", rand.Uint64(), rand.Uint64())
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
