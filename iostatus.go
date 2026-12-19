package n9m

import (
	"encoding/json"
	"fmt"
	"time"
)

// An IOStatus is an input status report: ignition and, when present, a position.
// Captured from an AD Plus 2.0 as DEVEMM/UPDATEIOSTATUS.
type IOStatus struct {
	// Ignition is ACC.A != 0. It is nil when PARAMETER has no ACC.
	Ignition *bool

	// Position is P. It is nil when PARAMETER has no P or P is null.
	Position *Position
}

// IOStatus decodes an input status report. Times in P are read in loc, the zone the
// device's own clock is set to.
//
// ACC is absent or null, or an object with A; P is absent or null, or a position
// object, whose coordinates and time are validated as in Counting. Unconfirmed: the
// earlier UPDATEIOSTATUSINFO reference looked for ACC and then PARAMETER.A; no
// capture of that operation carries it.
func (m *Message) IOStatus(loc *time.Location) (*IOStatus, error) {
	if m.Kind() != KindIOStatus {
		return nil, fmt.Errorf("n9m: %s is not an IO status report", m.Kind())
	}
	var p struct {
		ACC *struct {
			A int `json:"A"`
		} `json:"ACC"`
		P *json.RawMessage `json:"P"`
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
	return s, nil
}
