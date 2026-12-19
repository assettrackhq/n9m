package n9m

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// A Position is the P object that UPDATEIOSTATUS, SENDALARMINFO and UPPSTATISTICS
// carry. Captured from an AD Plus 2.0; what each letter means is read from values
// next to a known place, so the scales are marked where they are unconfirmed.
type Position struct {
	// Time is T, the device's own clock, read in the location given to the decoder.
	Time time.Time

	// Latitude is W and Longitude is J, after 纬度 and 经度, in degrees. A device with
	// no fix sends zeroes.
	Latitude  float64
	Longitude float64

	// Speed is S as sent. Unconfirmed: the unit; every capture so far is parked.
	Speed int

	// Heading is C as sent. Unconfirmed: it looks like hundredths of a degree (9940
	// beside a parked vehicle), and nothing has turned yet to confirm it.
	Heading int

	// Altitude is H as sent. Unconfirmed: it looks like metres (1209 near Lake
	// Victoria, which lies at about 1134).
	Altitude int

	// Valid is V == 0. A device without a fix sent V 1 with 0,0.
	Valid bool
}

type rawPosition struct {
	W string `json:"W"`
	J string `json:"J"`
	T string `json:"T"`
	S int    `json:"S"`
	C int    `json:"C"`
	H int    `json:"H"`
	V int    `json:"V"`
}

// decodePosition reads a P object. A position without T is an error: every capture
// carries one, and a position without a time cannot be placed.
func decodePosition(raw json.RawMessage, loc *time.Location) (*Position, error) {
	var r rawPosition
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("n9m: decode position: %w", err)
	}
	return r.position(loc)
}

func (r rawPosition) position(loc *time.Location) (*Position, error) {
	p := &Position{Speed: r.S, Heading: r.C, Altitude: r.H, Valid: r.V == 0}
	var err error
	if p.Latitude, err = parseCoordinate("latitude", r.W, 90); err != nil {
		return nil, err
	}
	if p.Longitude, err = parseCoordinate("longitude", r.J, 180); err != nil {
		return nil, err
	}
	if r.T == "" {
		return nil, errors.New("n9m: position has no time")
	}
	if p.Time, err = ParseTime(r.T, loc); err != nil {
		return nil, err
	}
	return p, nil
}
