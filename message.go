package n9m

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Modules a device or a server addresses. The firmware spells its own module and
// operation names, typos included; these constants keep the spelling it expects.
const (
	ModuleCertificate = "CERTIFICATE"      // session: connect, keepalive, media handshake
	ModuleDevEmm      = "DEVEMM"           // device events: passenger counting, tunnelled messages
	ModuleMediaStream = "MEDIASTREAMMODEL" // live view and playback
	ModuleStorm       = "STORM"            // recordings on the disk: calendar, file list
	ModuleConfig      = "CONFIGMODEL"      // device configuration
	ModuleEvem        = "EVEM"             // events: alarms
)

// Operations seen on the wire.
const (
	OpConnect               = "CONNECT"
	OpKeepalive             = "KEEPALIVE"
	OpCreateStream          = "CREATESTREAM"
	OpUppStatistics         = "UPPSTATISTICS"
	OpGet                   = "GET"
	OpGetCalendar           = "GETCALENDAR"
	OpQueryFileList         = "QUERYFILELIST"
	OpRequestAliveVideo     = "REQUESTALIVEVIDEO"
	OpRequestRemotePlayback = "REQUESTREMOTEPLAYBACK"
	OpControlRemotePlayback = "CONTROLREMOTEPLAYBACK"

	// OpDispatcherProxyMsg is spelled DISPATHERPROXYMSG by the firmware. The typo is
	// part of the protocol.
	OpDispatcherProxyMsg = "DISPATHERPROXYMSG"

	// OpUpdateIOStatusInfo is another model's input report: IO inputs, SERIAL,
	// REAL and TIMESTAMP. An AD Plus 2.0 sends OpUpdateIOStatus instead.
	OpUpdateIOStatusInfo = "UPDATEIOSTATUSINFO"

	// OpUpdateIOStatus carries ignition (ACC) and a position (P). Captured from an
	// AD Plus 2.0.
	OpUpdateIOStatus = "UPDATEIOSTATUS"

	// OpSendAlarmInfo is an alarm: its type, name, event UUID and a position.
	OpSendAlarmInfo = "SENDALARMINFO"

	// OpGetSupportService is the device listing the services it supports, sent after
	// CONNECT, once without SESSION and once with it.
	OpGetSupportService = "GETSUPPORTSERVICE"

	// OpDevInfoChangeUpload reports a change to the device's own information.
	OpDevInfoChangeUpload = "DEVINFOCHANGEUPLOAD"
)

// Error codes a device returns in RESPONSE.ERRORCODE. Only these three have been
// observed; the firmware has more and documents none.
const (
	ErrorNone = 0 // the command was accepted

	// ErrorStorage comes back from STORM when RFSTORAGE is 1.
	ErrorStorage = 6

	// ErrorTaskFull, cause "TASK FULL", means the device's single media task slot is
	// taken. A stream left behind by a dropped connection keeps it taken until the
	// device reboots.
	ErrorTaskFull = 26

	// ErrorNoTask comes back from CONTROLREMOTEPLAYBACK when the playback already
	// ended, and means there is nothing left to stop.
	ErrorNoTask = 40

	// ErrorMissingField comes back from STORM when SERIAL or TIMEZONEOFFSET is absent.
	ErrorMissingField = 42
)

// ErrNotJSON means a well-framed payload is not a JSON object. Devices send binary
// ping frames on the control channel; drop them silently rather than closing the
// connection.
var ErrNotJSON = errors.New("n9m: payload is not JSON")

// A Message is one JSON payload. Every field is optional, because the firmware uses
// several shapes: commands and their answers carry MODULE and OPERATION, telemetry
// carries neither and arrives with TASKID alone.
type Message struct {
	Module    string          `json:"MODULE,omitempty"`
	Operation string          `json:"OPERATION,omitempty"`
	Parameter json.RawMessage `json:"PARAMETER,omitempty"`
	Response  json.RawMessage `json:"RESPONSE,omitempty"`
	Session   string          `json:"SESSION,omitempty"`
	TaskID    string          `json:"TASKID,omitempty"`

	raw []byte
}

// IsJSON reports whether payload looks like a JSON object: its first byte that is not
// whitespace is '{'.
func IsJSON(payload []byte) bool {
	for _, b := range payload {
		switch b {
		case ' ', '\t', '\r', '\n':
			continue
		case '{':
			return true
		default:
			return false
		}
	}
	return false
}

// Parse decodes one frame's payload. The returned Message keeps a reference to
// payload for Raw and for the telemetry decoder, so it is valid only as long as the
// payload is; Parameter and Response are copies.
func Parse(payload []byte) (*Message, error) {
	if !IsJSON(payload) {
		return nil, ErrNotJSON
	}
	m := new(Message)
	if err := json.Unmarshal(payload, m); err != nil {
		return nil, fmt.Errorf("n9m: decode message: %w", err)
	}
	m.raw = payload
	return m, nil
}

// Raw returns the payload Parse was given. It aliases that buffer.
func (m *Message) Raw() []byte { return m.raw }

// Kind tells a server which decoder to reach for.
type Kind int

// The kinds of message a device sends.
const (
	KindUnknown Kind = iota

	// KindConnect is the first message on a control connection. Its PARAMETER holds
	// DSNO, the serial number, and that is the whole of the authentication.
	KindConnect

	// KindKeepalive arrives on a timer and must be answered or the device reconnects.
	KindKeepalive

	// KindCreateStream is the first message on a media connection.
	KindCreateStream

	// KindCounting is a passenger counting event: boardings and alightings at one door.
	KindCounting

	// KindTelemetry is the periodic device report. It carries no MODULE at all, only
	// TASKID, and its fields sit at the root of the JSON rather than under PARAMETER.
	KindTelemetry

	// KindChannelConfig is the answer to GetChannelConfig. The device answers inside
	// PARAMETER, where the placeholders were sent, not inside RESPONSE.
	KindChannelConfig

	// KindCommandResult is a device's answer to a media command.
	KindCommandResult

	// KindFileList is the answer to QueryFileList, correlated by RESPONSE.SERIAL.
	KindFileList

	// KindIOStatus is an input status report: ignition (ACC.A) and a position from
	// UPDATEIOSTATUS, or inputs, SERIAL, REAL and TIMESTAMP from UPDATEIOSTATUSINFO.
	// Read it with IOStatus.
	KindIOStatus

	// KindProxy is a message tunnelled through the device from something behind it.
	// Only the envelope is understood: PARAMETER.A is the direction, DT the type, L
	// the length and M a multiplex id.
	KindProxy

	// KindAlarm is EVEM / SENDALARMINFO.
	KindAlarm

	// KindSupportService is DEVEMM / GETSUPPORTSERVICE.
	KindSupportService

	// KindDevInfoChange is DEVEMM / DEVINFOCHANGEUPLOAD.
	KindDevInfoChange
)

var kindNames = [...]string{
	KindUnknown:        "unknown",
	KindConnect:        "connect",
	KindKeepalive:      "keepalive",
	KindCreateStream:   "create-stream",
	KindCounting:       "counting",
	KindTelemetry:      "telemetry",
	KindChannelConfig:  "channel-config",
	KindCommandResult:  "command-result",
	KindFileList:       "file-list",
	KindIOStatus:       "io-status",
	KindProxy:          "proxy",
	KindAlarm:          "alarm",
	KindSupportService: "support-service",
	KindDevInfoChange:  "dev-info-change",
}

func (k Kind) String() string {
	if int(k) < len(kindNames) && kindNames[k] != "" {
		return kindNames[k]
	}
	return fmt.Sprintf("Kind(%d)", int(k))
}

// Kind classifies the message. The order of the checks matters: telemetry is
// recognised by the absence of MODULE, so it has to be tested first.
func (m *Message) Kind() Kind {
	if m.Module == "" {
		if m.TaskID != "" {
			return KindTelemetry
		}
		return KindUnknown
	}
	if m.Operation == OpUpdateIOStatusInfo || m.Operation == OpUpdateIOStatus {
		return KindIOStatus
	}
	switch m.Module {
	case ModuleCertificate:
		switch m.Operation {
		case OpConnect:
			return KindConnect
		case OpKeepalive:
			return KindKeepalive
		case OpCreateStream:
			return KindCreateStream
		}
	case ModuleDevEmm:
		switch m.Operation {
		case OpUppStatistics:
			return KindCounting
		case OpDispatcherProxyMsg:
			return KindProxy
		case OpGetSupportService:
			return KindSupportService
		case OpDevInfoChangeUpload:
			return KindDevInfoChange
		}
	case ModuleEvem:
		if m.Operation == OpSendAlarmInfo {
			return KindAlarm
		}
	case ModuleStorm:
		if m.Operation == OpQueryFileList && !nullParameter(m.Response) {
			return KindFileList
		}
	case ModuleMediaStream:
		if !nullParameter(m.Response) {
			return KindCommandResult
		}
	case ModuleConfig:
		if m.Operation == OpGet {
			return KindChannelConfig
		}
	}
	return KindUnknown
}

// A Result is the RESPONSE object. Which fields are present depends on the command;
// ErrorCode is always there.
type Result struct {
	ErrorCode  int    `json:"ERRORCODE"`
	ErrorCause string `json:"ERRORCAUSE"`
	Serial     int    `json:"SERIAL"`
	CmdNo      int    `json:"CMDNO"`
	StreamName string `json:"STREAMNAME"`
}

// OK reports whether the device accepted the command.
func (r *Result) OK() bool { return r.ErrorCode == ErrorNone }

// Result decodes RESPONSE. It returns nil, nil when the message has none.
func (m *Message) Result() (*Result, error) {
	if nullParameter(m.Response) {
		return nil, nil
	}
	var wire struct {
		Result
		ErrorCode *int `json:"ERRORCODE"`
	}
	if err := json.Unmarshal(m.Response, &wire); err != nil {
		return nil, fmt.Errorf("n9m: decode RESPONSE: %w", err)
	}
	if wire.ErrorCode == nil {
		return nil, errors.New("n9m: RESPONSE has no ERRORCODE")
	}
	wire.Result.ErrorCode = *wire.ErrorCode
	return &wire.Result, nil
}

// The longest DSNO and the longest stream name a message may carry. Serials seen in
// captures are ten characters; the bounds leave room for other models and no more, so a
// connection cannot make a server key a map or write a log line with a megabyte.
const (
	MaxDSNOLen       = 32
	MaxStreamNameLen = 64
)

// printable reports whether s is 1..limit bytes of visible ASCII: no space, no control
// character, nothing outside 0x21..0x7e.
func printable(s string, limit int) bool {
	if s == "" || len(s) > limit {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// DSNO returns the serial number a CONNECT identifies itself with. It is not an IMEI
// and the device never proves it owns it. A serial longer than MaxDSNOLen, or with
// anything but visible ASCII in it, is an error.
func (m *Message) DSNO() (string, error) {
	var p struct {
		DSNO string `json:"DSNO"`
	}
	if err := json.Unmarshal(m.Parameter, &p); err != nil {
		return "", fmt.Errorf("n9m: decode PARAMETER: %w", err)
	}
	if p.DSNO == "" {
		return "", errors.New("n9m: PARAMETER has no DSNO")
	}
	if !printable(p.DSNO, MaxDSNOLen) {
		return "", fmt.Errorf("n9m: DSNO is not 1..%d characters of visible ASCII (%d bytes)", MaxDSNOLen, len(p.DSNO))
	}
	return p.DSNO, nil
}
