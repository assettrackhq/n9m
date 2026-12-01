package n9m

import (
	"fmt"
	"time"
)

// TimeLayout is how N9M writes a wall clock. There is no zone and no offset in it:
// the device writes its own local time, so a server has to know which zone the device
// is set to.
const TimeLayout = "20060102150405"

// ParseTime reads a device clock in loc. A nil loc is read as UTC, which is almost
// never what the device meant.
func ParseTime(s string, loc *time.Location) (time.Time, error) {
	if loc == nil {
		loc = time.UTC
	}
	t, err := time.ParseInLocation(TimeLayout, s, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("n9m: parse time %q: %w", s, err)
	}
	return t, nil
}

// FormatTime renders t the way commands carry a time. N9M has no zone, so t must
// already be in the device's own: FormatTime(t.In(deviceZone)).
func FormatTime(t time.Time) string { return t.Format(TimeLayout) }
