package n9m

import (
	"encoding/binary"
	"errors"
	"io"
)

// HeaderLen is the length of the fixed header in front of every N9M payload:
//
//	offset  size  value
//	0       1     0x08        constant
//	1..5    5     0x00        reserved
//	6..7    2     uint16 BE   length of the JSON payload that follows
//	8       1     0x52 ('R')  constant
//	9..11   3     0x00        reserved
//	12..    N     payload     exactly N bytes, a trailing '\n' is optional
const HeaderLen = 12

// MaxPayload is the largest payload a frame can carry: the length field is a uint16.
const MaxPayload = 0xffff

const (
	markerByte = 0x08
	typeByte   = 0x52
)

var (
	// ErrShortFrame means the buffer holds less than one whole frame. Read more and
	// try again; it is not a protocol error.
	ErrShortFrame = errors.New("n9m: incomplete frame")

	// ErrHeader means the two constant bytes are not where a frame has them.
	ErrHeader = errors.New("n9m: not an n9m frame header")

	// ErrPayloadTooLarge means a payload does not fit the uint16 length field.
	ErrPayloadTooLarge = errors.New("n9m: payload larger than 65535 bytes")
)

// AppendFrame appends payload, with its header, to dst and returns the extended slice.
func AppendFrame(dst, payload []byte) ([]byte, error) {
	if len(payload) > MaxPayload {
		return dst, ErrPayloadTooLarge
	}
	var header [HeaderLen]byte
	header[0] = markerByte
	binary.BigEndian.PutUint16(header[6:8], uint16(len(payload)))
	header[8] = typeByte
	dst = append(dst, header[:]...)
	return append(dst, payload...), nil
}

// ParseFrame reads one frame from the front of buf. The returned payload aliases buf,
// and n is how many bytes the frame took, so the next frame starts at buf[n:].
func ParseFrame(buf []byte) (payload []byte, n int, err error) {
	if len(buf) < HeaderLen {
		return nil, 0, ErrShortFrame
	}
	if buf[0] != markerByte || buf[8] != typeByte {
		return nil, 0, ErrHeader
	}
	length := int(binary.BigEndian.Uint16(buf[6:8]))
	total := HeaderLen + length
	if len(buf) < total {
		return nil, 0, ErrShortFrame
	}
	return buf[HeaderLen:total], total, nil
}

// FrameReader reads whole frames off a connection. TCP read boundaries have nothing to
// do with frame boundaries, so this blocks until a frame is complete.
type FrameReader struct {
	r      io.Reader
	header [HeaderLen]byte
	buf    []byte
}

// NewFrameReader wraps r. Give it a *bufio.Reader if r is a bare connection.
func NewFrameReader(r io.Reader) *FrameReader {
	return &FrameReader{r: r}
}

// Next returns the next frame's payload. It aliases the reader's buffer and stays
// valid until the following call to Next. At the end of the stream it returns
// io.EOF.
func (fr *FrameReader) Next() ([]byte, error) {
	if _, err := io.ReadFull(fr.r, fr.header[:]); err != nil {
		return nil, err
	}
	if fr.header[0] != markerByte || fr.header[8] != typeByte {
		return nil, ErrHeader
	}
	length := int(binary.BigEndian.Uint16(fr.header[6:8]))
	if cap(fr.buf) < length {
		fr.buf = make([]byte, length)
	}
	payload := fr.buf[:length]
	if _, err := io.ReadFull(fr.r, payload); err != nil {
		return nil, err
	}
	return payload, nil
}
