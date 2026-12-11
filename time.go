package n9m

import (
	"fmt"
	"time"
)

// TimeLayout is how N9M writes a wall clock. There is no zone and no offset in it:
// the device writes its own local time, so a server has to know which zone the device
// is set to.
const TimeLayout = "20060102150405"

// A device clock that has lost its battery reads from year 0 or 1970, and a corrupt
// field reads as anything. No recorder in service predates MinYear, so a time outside
// MinYear..MaxYear is an error instead of a value that sorts before or after every
// real event.
const (
	MinYear = 2000
	MaxYear = 2100
)

// ParseTime reads a device clock in loc. A nil loc is read as UTC, which is almost
// never what the device meant. A field that is not a real date and time, such as month
// 13 or 25:00:00, is an error rather than being carried over into the next day, and so
// is a year outside MinYear..MaxYear.
func ParseTime(s string, loc *time.Location) (time.Time, error) {
	if loc == nil {
		loc = time.UTC
	}
	t, err := time.ParseInLocation(TimeLayout, s, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("n9m: parse time %q: %w", s, err)
	}
	if y := t.Year(); y < MinYear || y > MaxYear {
		return time.Time{}, fmt.Errorf("n9m: parse time %q: year %d outside %d..%d", s, y, MinYear, MaxYear)
	}
	return t, nil
}

// FormatTime renders t the way commands carry a time. N9M has no zone, so t must
// already be in the device's own: FormatTime(t.In(deviceZone)).
func FormatTime(t time.Time) string { return t.Format(TimeLayout) }
