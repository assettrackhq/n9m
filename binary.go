package n9m

import (
	"encoding/binary"
	"fmt"
	"time"
)

// BinaryPayloadLen is the length of the binary position frame's payload. The control
// channel carries one every 30 seconds in the AD Plus 2.0 captures.
const BinaryPayloadLen = 40

// A BinaryPosition is the 40-byte payload of a binary position frame. It was inferred
// from a capture next to the JSON position report (P) of the same moment: longitude,
// heading and altitude match the JSON report's J, C and H. The time is the device's own
// clock, read in the location passed to DecodeBinaryPosition.
//
// Layout:
//
//	offset  size  value
//	0..2    2     zero in all samples
//	2       1     flag, 0 or 1; Unconfirmed: meaning
//	3       1     zero in all samples
//	4..8    4     longitude, uint32 BE, sign in bit 31, millionths of a degree
//	8..12   4     latitude, same encoding
//	12..16  4     speed as sent; zero in all samples, Unconfirmed: what it is and its unit
//	16..20  4     heading, uint32 BE, matches JSON C
//	20..24  4     altitude, uint32 BE, matches JSON H
//	24..38  14    ASCII device-local time, layout TimeLayout
//	38..40  2     zero in all samples
type BinaryPosition struct {
	// Latitude and Longitude are degrees, with the sign in bit 31 of the raw
	// millionths field rather than in two's complement.
	Latitude  float64
	Longitude float64

	// Heading is the raw uint32 from the frame, matching JSON P.C in the capture.
	// Unconfirmed: the unit, which in the JSON report looks like hundredths of a
	// degree.
	Heading uint32

	// Altitude is the raw uint32 from the frame, matching JSON P.H in the capture.
	// Unconfirmed: the unit, which in the JSON report looks like metres.
	Altitude uint32

	// Speed is the raw uint32 from the frame. Every sample is zero. Unconfirmed:
	// whether this field is speed at all, and its unit.
	Speed uint32

	// Flag is byte 2 as sent, 0 or 1 in the samples. Unconfirmed: what it means.
	Flag byte

	// Time is the device's own clock, read in the location given to the decoder.
	Time time.Time
}

// DecodeBinaryPosition decodes a 40-byte binary position payload. A payload whose
// length is not BinaryPayloadLen, a coordinate whose magnitude is outside ±90
// (latitude) or ±180 (longitude) degrees, and a time rejected by ParseTime are errors.
func DecodeBinaryPosition(payload []byte, loc *time.Location) (*BinaryPosition, error) {
	if len(payload) != BinaryPayloadLen {
		return nil, fmt.Errorf("n9m: binary position is %d bytes, want %d", len(payload), BinaryPayloadLen)
	}
	lon, err := decodeBinaryCoordinate("longitude", binary.BigEndian.Uint32(payload[4:8]), 180)
	if err != nil {
		return nil, err
	}
	lat, err := decodeBinaryCoordinate("latitude", binary.BigEndian.Uint32(payload[8:12]), 90)
	if err != nil {
		return nil, err
	}
	clock := string(payload[24:38])
	t, err := ParseTime(clock, loc)
	if err != nil {
		return nil, err
	}
	return &BinaryPosition{
		Latitude:  lat,
		Longitude: lon,
		Heading:   binary.BigEndian.Uint32(payload[16:20]),
		Altitude:  binary.BigEndian.Uint32(payload[20:24]),
		Speed:     binary.BigEndian.Uint32(payload[12:16]),
		Flag:      payload[2],
		Time:      t,
	}, nil
}

// decodeBinaryCoordinate reads a sign-magnitude coordinate in millionths of a degree:
// bit 31 is the sign and the remaining bits are the magnitude. A magnitude beyond
// ±limit degrees is an error.
func decodeBinaryCoordinate(name string, raw uint32, limit float64) (float64, error) {
	const (
		signBit = uint32(1) << 31
		scale   = 1e6
	)
	mag := raw &^ signBit
	v := float64(mag) / scale
	if raw&signBit != 0 && mag != 0 {
		v = -v
	}
	if v < -limit || v > limit {
		return 0, fmt.Errorf("n9m: binary position %s %f is outside ±%g degrees", name, v, limit)
	}
	return v, nil
}
