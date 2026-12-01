package annexb

import "time"

// DefaultFPS stands in when the device's configured frame rate is unknown. It is the
// rate the stock configuration ships with.
const DefaultFPS = 15.0

// A Clock makes up the presentation timestamps the media channel does not carry.
// Call Next once per picture, in order; the result is the offset from the start of
// the stream. Nothing checks this against the wall clock, and playback arrives far
// faster than real time, so these are stream positions, not instants.
type Clock struct {
	// FPS is the channel's configured frame rate, from the device configuration. A
	// zero or negative value is read as DefaultFPS.
	FPS float64

	pictures int64
}

// Next returns the timestamp of the next picture and counts it.
func (c *Clock) Next() time.Duration {
	fps := c.FPS
	if fps <= 0 {
		fps = DefaultFPS
	}
	d := time.Duration(float64(c.pictures) * float64(time.Second) / fps)
	c.pictures++
	return d
}

// Pictures is how many pictures the clock has handed out a timestamp for. A server
// deciding how much of a recording it has collected counts these, because the device
// ignores the end time it was asked for.
func (c *Clock) Pictures() int64 { return c.pictures }
