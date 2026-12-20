package n9m

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode"
	"unicode/utf8"
)

// The longest ALARMNAME and SER an alarm may carry. ALARMNAME is a display name,
// so spaces are allowed in it; SER is an identifier.
const (
	MaxAlarmNameLen   = 64
	MaxAlarmSourceLen = 32
)

// An Alarm is an EVEM / SENDALARMINFO event: an alarm the device raised, with the
// position it had at the time.
//
// The two AD Plus 2.0 captures carry the same EVTUUID and ALARMNAME, the first with
// CMDTYPE 1 and the second, 257 seconds later, with CMDTYPE 0. They read as the start
// and the end of one alarm. Unconfirmed: what CMDTYPE means beyond that, and whether
// every alarm sends both events.
type Alarm struct {
	// Type is ALARMTYPE. Unconfirmed: the type numbering. Both captures carry 105,
	// named "Truck GPS Alarm".
	Type int

	// Name is ALARMNAME, the display name, 1..MaxAlarmNameLen characters of
	// printable ASCII including spaces.
	Name string

	// Source is SER. Both captures carry "GPS_ALARM". Unconfirmed: what other
	// values the device sends; it is kept as written.
	Source string

	// UUID is EVTUUID, a hyphenated UUID identifying the alarm. The two captures
	// share one across their CMDTYPE 1 and CMDTYPE 0 events.
	UUID string

	// CmdNo is CMDNO, the event number echoed in the acknowledgement.
	CmdNo int

	// CmdType is CMDTYPE as sent. Unconfirmed: the captures show 1 then 0 for one
	// EVTUUID; no other value has been seen.
	CmdType int

	// Start reports whether CmdType is 1. Unconfirmed: the captures show CMDTYPE 1
	// then 0 for one EVTUUID, which reads as start then end; no other value has
	// been seen.
	Start bool

	// Time is CURRENTTIME, the device's clock as epoch seconds, in UTC. It falls in
	// MinYear..MaxYear.
	Time time.Time

	// Position is P, the fix stamped on the alarm. It is nil when P is absent or
	// null.
	Position *Position

	// Extra holds the PARAMETER fields this decoder does not type: in the captures,
	// ALARMAS, ALARMCOUNT, ALARMUID, ATYPE, CTS, L, LCH, REAL, RUN, SECNO and
	// TRIGGERTYPE. Their raw JSON values are kept as they arrived. Unconfirmed: what
	// those fields mean; they are not interpreted here.
	Extra map[string]json.RawMessage
}

// Alarm decodes an alarm event. Times in P are read in loc, the zone the device's
// own clock is set to; CURRENTTIME is epoch seconds and is not affected by loc.
//
// CMDNO, EVTUUID, ALARMNAME, SER and CURRENTTIME are required. ALARMTYPE and
// CMDTYPE are required too and may not be null, but may be zero; ALARMTYPE, CMDTYPE
// and CMDNO below zero are errors, EVTUUID must look like a UUID (8-4-4-4-12 hex
// digits), ALARMNAME and SER have to be printable ASCII within their limits, and
// CURRENTTIME must fall in MinYear..MaxYear. P is absent or null, leaving Position
// nil, or a position object; a position without a time is an error, and a coordinate
// that is not finite or beyond ±90 (latitude) or ±180 (longitude) is an error too.
func (m *Message) Alarm(loc *time.Location) (*Alarm, error) {
	if m.Kind() != KindAlarm {
		return nil, fmt.Errorf("n9m: %s is not an alarm", m.Kind())
	}
	var p struct {
		AlarmType   *int             `json:"ALARMTYPE"`
		AlarmName   string           `json:"ALARMNAME"`
		Ser         string           `json:"SER"`
		EvtUUID     string           `json:"EVTUUID"`
		CmdNo       *int             `json:"CMDNO"`
		CmdType     *int             `json:"CMDTYPE"`
		CurrentTime *int64           `json:"CURRENTTIME"`
		P           *json.RawMessage `json:"P"`
	}
	if err := json.Unmarshal(m.Parameter, &p); err != nil {
		return nil, fmt.Errorf("n9m: decode alarm: %w", err)
	}

	// The acknowledgement echoes CMDNO, and an event without an EVTUUID cannot be
	// tied to the rest of its alarm.
	if p.CmdNo == nil {
		return nil, errors.New("n9m: alarm has no CMDNO")
	}
	if p.AlarmType == nil {
		return nil, errors.New("n9m: alarm has no ALARMTYPE")
	}
	if p.CmdType == nil {
		return nil, errors.New("n9m: alarm has no CMDTYPE")
	}
	if p.EvtUUID == "" {
		return nil, errors.New("n9m: alarm has no EVTUUID")
	}
	if p.CurrentTime == nil {
		return nil, errors.New("n9m: alarm has no CURRENTTIME")
	}
	for _, c := range []struct {
		name string
		n    int
	}{{"ALARMTYPE", *p.AlarmType}, {"CMDNO", *p.CmdNo}, {"CMDTYPE", *p.CmdType}} {
		if c.n < 0 {
			return nil, fmt.Errorf("n9m: alarm %s is negative: %d", c.name, c.n)
		}
	}
	// ALARMNAME is a display name ("Truck GPS Alarm" in the captures) and firmware
	// set to another language writes it in that language, so any UTF-8 without
	// control characters passes.
	if !displayText(p.AlarmName, MaxAlarmNameLen) {
		return nil, fmt.Errorf("n9m: alarm ALARMNAME is not 1..%d bytes of UTF-8 text (%d bytes)", MaxAlarmNameLen, len(p.AlarmName))
	}
	if !printable(p.Ser, MaxAlarmSourceLen) {
		return nil, fmt.Errorf("n9m: alarm SER is not 1..%d characters of visible ASCII (%d bytes)", MaxAlarmSourceLen, len(p.Ser))
	}
	if !validUUID(p.EvtUUID) {
		return nil, fmt.Errorf("n9m: alarm EVTUUID %q is not a UUID", p.EvtUUID)
	}

	first := time.Date(MinYear, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	past := time.Date(MaxYear+1, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	if *p.CurrentTime < first || *p.CurrentTime >= past {
		return nil, fmt.Errorf("n9m: alarm CURRENTTIME %d outside the years %d..%d", *p.CurrentTime, MinYear, MaxYear)
	}
	var pos *Position
	if p.P != nil {
		var err error
		if pos, err = decodePosition(*p.P, loc); err != nil {
			return nil, err
		}
	}

	a := &Alarm{
		Type:     *p.AlarmType,
		Name:     p.AlarmName,
		Source:   p.Ser,
		UUID:     p.EvtUUID,
		CmdNo:    *p.CmdNo,
		CmdType:  *p.CmdType,
		Start:    *p.CmdType == 1,
		Time:     time.Unix(*p.CurrentTime, 0).UTC(),
		Position: pos,
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(m.Parameter, &raw); err != nil {
		return nil, fmt.Errorf("n9m: decode alarm: %w", err)
	}
	for k, v := range raw {
		switch k {
		case "ALARMTYPE", "ALARMNAME", "SER", "EVTUUID", "CMDNO", "CMDTYPE", "CURRENTTIME", "P":
			continue
		}
		if a.Extra == nil {
			a.Extra = make(map[string]json.RawMessage)
		}
		a.Extra[k] = v
	}
	return a, nil
}

// validUUID reports whether s has the 8-4-4-4-12 hyphenated shape of a UUID with
// hex digits, upper or lower case.
func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		switch i {
		case 8, 13, 18, 23:
			if s[i] != '-' {
				return false
			}
		default:
			c := s[i]
			if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
				return false
			}
		}
	}
	return true
}

// AckAlarm answers an alarm event. CmdNo comes from the alarm, as with counting.
//
// Unconfirmed: no capture of the server's answer; modelled on the counting
// acknowledgement.
func AckAlarm(session string, cmdNo int) []byte {
	return mustJSON(struct {
		Module    string `json:"MODULE"`
		Session   string `json:"SESSION"`
		Operation string `json:"OPERATION"`
		Response  struct {
			ErrorCode  int    `json:"ERRORCODE"`
			ErrorCause string `json:"ERRORCAUSE"`
			CmdNo      int    `json:"CMDNO"`
		} `json:"RESPONSE"`
	}{
		Module:    ModuleEvem,
		Session:   session,
		Operation: OpSendAlarmInfo,
		Response: struct {
			ErrorCode  int    `json:"ERRORCODE"`
			ErrorCause string `json:"ERRORCAUSE"`
			CmdNo      int    `json:"CMDNO"`
		}{CmdNo: cmdNo},
	})
}

// displayText reports whether s is 1..limit bytes of valid UTF-8 with no control
// characters, so it cannot carry a line break or an escape sequence into a log.
func displayText(s string, limit int) bool {
	if len(s) == 0 || len(s) > limit || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
