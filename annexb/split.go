package annexb

import (
	"bytes"
	"errors"
	"fmt"
)

// DefaultLimit is how much one NAL unit may buffer before a Splitter gives up. A
// stream that never sends another start code would otherwise grow without bound, and
// the media connection is open to anything that can reach the port.
const DefaultLimit = 4 << 20

// ErrTooLarge means a single NAL unit passed the limit.
var ErrTooLarge = errors.New("annexb: nal unit over limit")

var startCode = []byte{0x00, 0x00, 0x01}

// A Splitter turns the arbitrary chunks a TCP connection delivers into whole NAL
// units. Write what arrives, then call Next until it returns false. When the input
// has ended cleanly, call Flush for the final unit that Next still holds.
//
// The zero value is ready to use.
type Splitter struct {
	// Limit overrides DefaultLimit when non-zero.
	Limit int

	buf []byte
	off int
	err error

	// scanned is how far into buf a search for the end of the current unit has
	// already got, so a unit that arrives in many small chunks is not rescanned from
	// its start on every Next. It is zero whenever buf does not begin at a start code.
	scanned int
}

// Write appends a chunk off the connection. It implements io.Writer, so an
// io.Copy into a Splitter works, but then nothing calls Next: read and split in
// turns instead.
func (s *Splitter) Write(p []byte) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	if limit := s.limit(); len(s.buf)-s.off+len(p) > limit {
		s.err = fmt.Errorf("%w: %d bytes buffered, limit %d", ErrTooLarge, len(s.buf)-s.off+len(p), limit)
		return 0, s.err
	}
	s.buf = append(s.buf, p...)
	return len(p), nil
}

// Next returns the next whole NAL unit, including its leading start code, and reports
// whether there was one. The slice aliases the Splitter's buffer and is valid only
// until the next call to Next.
//
// A NAL unit is only whole once the start code after it has arrived, so the last unit
// of a stream stays in the buffer until the connection closes or Flush is called.
func (s *Splitter) Next() ([]byte, bool) {
	if s.err != nil {
		return nil, false
	}
	s.compact()

	start := index(s.buf, 0)
	if start < 0 {
		// A start code can straddle a chunk boundary, so keep its first two bytes.
		if n := len(s.buf); n > len(startCode)-1 {
			s.buf = s.buf[:copy(s.buf, s.buf[n-(len(startCode)-1):])]
		}
		return nil, false
	}
	end := index(s.buf, max(start+len(startCode), s.scanned))
	if end < 0 {
		if start > 0 {
			s.buf = s.buf[:copy(s.buf, s.buf[start:])]
		}
		// The last two bytes may be the beginning of a start code the next chunk completes.
		s.scanned = max(s.scanned, len(s.buf)-(len(startCode)-1))
		return nil, false
	}
	s.off = end
	return s.buf[start:end], true
}

// Flush returns the final buffered NAL unit after Next has returned false at the end
// of the input. It returns false when no unit is buffered or the buffer holds only a
// start code with no NAL unit after it, so a partial delimiter is never delivered.
// The slice aliases the Splitter's buffer and is valid only until the next call.
func (s *Splitter) Flush() ([]byte, bool) {
	if s.err != nil {
		return nil, false
	}
	s.compact()
	start := index(s.buf, 0)
	if start < 0 || len(s.buf)-start <= len(startCode) {
		return nil, false
	}
	unit := s.buf[start:]
	s.buf = s.buf[:0]
	s.scanned = 0
	return unit, true
}

// Err reports why Next stopped, if it was not for want of bytes.
func (s *Splitter) Err() error { return s.err }

// Buffered is how many bytes are waiting for a start code.
func (s *Splitter) Buffered() int { return len(s.buf) - s.off }

func (s *Splitter) compact() {
	if s.off > 0 {
		s.buf = s.buf[:copy(s.buf, s.buf[s.off:])]
		s.off = 0
		s.scanned = 0
	}
}

func (s *Splitter) limit() int {
	if s.Limit > 0 {
		return s.Limit
	}
	return DefaultLimit
}

func index(buf []byte, from int) int {
	if from >= len(buf) {
		return -1
	}
	i := bytes.Index(buf[from:], startCode)
	if i < 0 {
		return -1
	}
	return from + i
}
