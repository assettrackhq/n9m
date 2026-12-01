package n9m

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"
)

// A Door is which door of the vehicle a counting event belongs to. The firmware
// numbers doors from 1; everything above the first is treated as a rear door, which
// is what two-door buses in the field do.
type Door int

// The doors a counting event can name.
const (
	DoorFront Door = iota
	DoorRear
)

func (d Door) String() string {
	if d == DoorFront {
		return "front"
	}
	return "rear"
}

// A CountingEvent is one passenger counting report: how many boarded and how many
// got off at one door, with the position and the time the device recorded for it.
type CountingEvent struct {
	// CmdNo has to go back in the acknowledgement or the device sends the event again.
	CmdNo int

	// On and Off are boardings (UPP) and alightings (DOWNP) since the last event.
	On  int
	Off int

	// DoorID is the door as the device numbers it, from 1.
	DoorID int

	// Lat and Lon are the position the device stamped on the event. A device without a
	// fix sends zeroes, which Valid reports on.
	Lat float64
	Lon float64

	// Time is the device's own clock, read in the location given to Counting.
	Time time.Time

	param []byte
}

// Door maps DoorID onto the front or the rear of the vehicle.
func (e *CountingEvent) Door() Door {
	if e.DoorID <= 1 {
		return DoorFront
	}
	return DoorRear
}

// Valid reports whether the position is usable. Devices with no fix send 0,0.
func (e *CountingEvent) Valid() bool {
	return e.Lat != 0 || e.Lon != 0
}

// Fingerprint identifies the event by its own bytes.
//
// A device that reconnects resends the counting events it has not seen acknowledged,
// byte for byte, CMDNO included — in one fleet that inflated the daily count by about
// half. Hashing the PARAMETER object catches those: a resent event has the
// fingerprint of the original. Two separate events with identical counts, door,
// position and second collapse into one as well, which is the price of the method.
func (e *CountingEvent) Fingerprint() string {
	sum := sha256.Sum256(e.param)
	return hex.EncodeToString(sum[:])
}

// Counting decodes a counting event. Times are read in loc, the zone the device's own
// clock is set to.
func (m *Message) Counting(loc *time.Location) (*CountingEvent, error) {
	if m.Module != ModuleDevEmm || m.Operation != OpUppStatistics {
		return nil, fmt.Errorf("n9m: %s/%s is not a counting event", m.Module, m.Operation)
	}
	var p struct {
		CmdNo  int `json:"CMDNO"`
		On     int `json:"UPP"`
		Off    int `json:"DOWNP"`
		DoorID int `json:"DOORID"`
		P      struct {
			// The device writes coordinates and its clock as strings. W is the
			// latitude and J the longitude, after 纬度 and 经度.
			W string `json:"W"`
			J string `json:"J"`
			T string `json:"T"`
		} `json:"P"`
	}
	if err := json.Unmarshal(m.Parameter, &p); err != nil {
		return nil, fmt.Errorf("n9m: decode counting event: %w", err)
	}

	e := &CountingEvent{
		CmdNo:  p.CmdNo,
		On:     p.On,
		Off:    p.Off,
		DoorID: p.DoorID,
		param:  m.Parameter,
	}
	if p.P.W != "" {
		lat, err := strconv.ParseFloat(p.P.W, 64)
		if err != nil {
			return nil, fmt.Errorf("n9m: counting latitude %q: %w", p.P.W, err)
		}
		e.Lat = lat
	}
	if p.P.J != "" {
		lon, err := strconv.ParseFloat(p.P.J, 64)
		if err != nil {
			return nil, fmt.Errorf("n9m: counting longitude %q: %w", p.P.J, err)
		}
		e.Lon = lon
	}
	if p.P.T != "" {
		t, err := ParseTime(p.P.T, loc)
		if err != nil {
			return nil, err
		}
		e.Time = t
	}
	return e, nil
}
