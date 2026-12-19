package n9m

import (
	"encoding/json"
	"fmt"
	"time"
)

// The longest input NAME and NSER and the highest SNO an UPDATEIOSTATUSINFO
// report may carry. NAME is display text and NSER an identifier.
const (
	MaxInputNameLen  = 64
	MaxInputShortLen = 32
	MaxInputNo       = 64
)

// An Input is one entry of IO in an UPDATEIOSTATUSINFO report.
type Input struct {
	// No is SNO, the input number, 1..MaxInputNo.
	No int

	// Name is NAME, the display name: 1..MaxInputNameLen bytes of UTF-8 text
	// without control characters.
	Name string

	// Short is NSER, the short identifier: 1..MaxInputShortLen characters of
	// visible ASCII.
	Short string

	// State is S as sent. Unconfirmed: what the numbers mean; the sample carries
	// 0 and 1.
	State int

	// Value is U as sent. Unconfirmed: what it measures or is scaled by; the
	// sample carries 0, 19 and 20.
	Value int
}

// An IOStatus is an input status report: ignition and, when present, a position,
// from the AD Plus 2.0's DEVEMM/UPDATEIOSTATUS, or the inputs, serial and timestamp
// from another model's DEVEMM/UPDATEIOSTATUSINFO.
type IOStatus struct {
	// Ignition is ACC.A != 0. It is nil when PARAMETER has no ACC.
	Ignition *bool

	// Position is P. It is nil when PARAMETER has no P or P is null.
	Position *Position

	// Inputs is IO, the inputs an UPDATEIOSTATUSINFO report carries. Nil when
	// PARAMETER has no IO.
	Inputs []Input

	// Serial is SERIAL as sent. It is nil when PARAMETER has no SERIAL.
	// Unconfirmed: what a server would echo it in; no answer was observed. The
	// recorder did not resend a serial left unanswered, so no answer is sent.
	Serial *int

	// Real is REAL as sent. It is nil when PARAMETER has no REAL. Unconfirmed:
	// what it reports; the sample carries 0.
	Real *int

	// Time is TIMESTAMP, epoch seconds. It is zero when PARAMETER has no
	// TIMESTAMP and otherwise falls in MinYear..MaxYear. Unconfirmed: whether
	// the device means UTC or its local clock.
	Time time.Time
}

// IOStatus decodes an input status report. Times in P are read in loc, the zone the
// device's own clock is set to; TIMESTAMP is epoch seconds and is not affected by loc.
//
// ACC is absent or null, or an object with A; P is absent or null, or a position
// object, whose coordinates and time are validated as in Counting. IO is absent or
// null, or an array of inputs, each with SNO in 1..MaxInputNo, NAME display text
// within MaxInputNameLen, NSER visible ASCII within MaxInputShortLen, and
// non-negative S and U. SERIAL and REAL, when present, may not be negative, and
// TIMESTAMP, when present, has to fall in MinYear..MaxYear.
func (m *Message) IOStatus(loc *time.Location) (*IOStatus, error) {
	if m.Kind() != KindIOStatus {
		return nil, fmt.Errorf("n9m: %s is not an IO status report", m.Kind())
	}
	var p struct {
		ACC *struct {
			A int `json:"A"`
		} `json:"ACC"`
		P  *json.RawMessage `json:"P"`
		IO []struct {
			Name  string `json:"NAME"`
			Short string `json:"NSER"`
			State int    `json:"S"`
			No    int    `json:"SNO"`
			Value int    `json:"U"`
		} `json:"IO"`
		Real      *int   `json:"REAL"`
		Serial    *int   `json:"SERIAL"`
		Timestamp *int64 `json:"TIMESTAMP"`
	}
	if err := json.Unmarshal(m.Parameter, &p); err != nil {
		return nil, fmt.Errorf("n9m: decode IO status: %w", err)
	}
	s := new(IOStatus)
	if p.ACC != nil {
		ignition := p.ACC.A != 0
		s.Ignition = &ignition
	}
	if p.P != nil {
		position, err := decodePosition(*p.P, loc)
		if err != nil {
			return nil, err
		}
		s.Position = position
	}
	for _, in := range p.IO {
		if in.No < 1 || in.No > MaxInputNo {
			return nil, fmt.Errorf("n9m: IO SNO %d outside 1..%d", in.No, MaxInputNo)
		}
		if !displayText(in.Name, MaxInputNameLen) {
			return nil, fmt.Errorf("n9m: IO NAME is not 1..%d bytes of UTF-8 text (%d bytes)", MaxInputNameLen, len(in.Name))
		}
		if !printable(in.Short, MaxInputShortLen) {
			return nil, fmt.Errorf("n9m: IO NSER is not 1..%d characters of visible ASCII (%d bytes)", MaxInputShortLen, len(in.Short))
		}
		for _, c := range []struct {
			name string
			n    int
		}{{"S", in.State}, {"U", in.Value}} {
			if c.n < 0 {
				return nil, fmt.Errorf("n9m: IO %s is negative: %d", c.name, c.n)
			}
		}
		s.Inputs = append(s.Inputs, Input{
			No:    in.No,
			Name:  in.Name,
			Short: in.Short,
			State: in.State,
			Value: in.Value,
		})
	}
	for _, c := range []struct {
		name   string
		value  *int
		assign **int
	}{
		{"SERIAL", p.Serial, &s.Serial},
		{"REAL", p.Real, &s.Real},
	} {
		if c.value == nil {
			continue
		}
		if *c.value < 0 {
			return nil, fmt.Errorf("n9m: IO status %s is negative: %d", c.name, *c.value)
		}
		v := *c.value
		*c.assign = &v
	}
	if p.Timestamp != nil {
		first := time.Date(MinYear, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
		past := time.Date(MaxYear+1, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
		if *p.Timestamp < first || *p.Timestamp >= past {
			return nil, fmt.Errorf("n9m: IO status TIMESTAMP %d outside the years %d..%d", *p.Timestamp, MinYear, MaxYear)
		}
		s.Time = time.Unix(*p.Timestamp, 0).UTC()
	}
	return s, nil
}
