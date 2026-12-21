package n9m

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// HeaderLen is the length of the fixed header in front of every N9M payload:
//
//	offset  size  value
//	0       1     0x08        constant
//	1..2    2     uint16 BE   frame type (FrameType)
//	3..4    2     0x00        reserved
//	5..7    3     uint24 BE   length of the payload that follows
//	8       1     0x52 ('R')  constant
//	9..11   3     0x00        reserved
//	12..    N     payload     exactly N bytes; JSON for types 0x0000 and 0x1e16
//	                          (telemetry), binary for 0x1602, a framed picture
//	                          for a media type on the media channel; a trailing
//	                          '\n' is optional
const HeaderLen = 12

// MaxPayload is the largest payload AppendFrame accepts, keeping command and
// acknowledgement frames small. A frame read from a device may be larger: the
// header's length field is 24 bits.
const MaxPayload = 0xffff

// MaxReadPayload is the largest payload ParseFrame and FrameReader accept from a
// device: a 2592x1920 H.265 key picture is well under it. A frame whose header
// declares a longer payload is rejected with ErrFrameTooLarge before any payload
// is allocated or read.
const MaxReadPayload = 8 << 20

const (
	markerByte = 0x08
	typeByte   = 0x52
)

// FrameType is the payload type held in header bytes 1..2 as a big-endian uint16.
type FrameType uint16

// Frame types observed in header bytes 1..2.
const (
	// FrameTypeJSON is an ordinary JSON message. Telemetry reports also carry JSON
	// under FrameTypeTelemetry.
	FrameTypeJSON FrameType = 0x0000

	// FrameTypeTelemetry is a telemetry report, carrying JSON with bytes 1..2 set
	// to 0x1e 0x16.
	FrameTypeTelemetry FrameType = 0x1e16

	// FrameTypeBinary is the 40-byte binary position frame decoded by
	// DecodeBinaryPosition, with bytes 1..2 set to 0x16 0x02.
	FrameTypeBinary FrameType = 0x1602

	// FrameTypeMedia is one framed live picture on a media connection: 0x0200 plus
	// the 0-based camera index in its low byte (0x0200 for camera 1, 0x0201 for
	// camera 2, up to 0x021f). Read it with MediaReader.
	FrameTypeMedia FrameType = 0x0200

	// FrameTypePlaybackMedia is one framed playback picture on a media connection:
	// 0x0400 plus the 0-based camera index in its low byte (0x0400 for camera 1, up
	// to 0x041f). The camera numbering is assumed by analogy with live; captures so
	// far showed only the first camera. Read it with MediaReader.
	FrameTypePlaybackMedia FrameType = 0x0400
)

func (t FrameType) String() string {
	switch t {
	case FrameTypeJSON:
		return "json"
	case FrameTypeTelemetry:
		return "telemetry"
	case FrameTypeBinary:
		return "binary"
	case FrameTypeMedia:
		return "media"
	case FrameTypePlaybackMedia:
		return "playback media"
	}
	return fmt.Sprintf("FrameType(0x%04x)", uint16(t))
}

var (
	// ErrShortFrame means the buffer holds less than one whole frame. Read more and
	// try again; it is not a protocol error.
	ErrShortFrame = errors.New("n9m: incomplete frame")

	// ErrHeader means the two constant bytes are not where a frame has them.
	ErrHeader = errors.New("n9m: not an n9m frame header")

	// ErrPayloadTooLarge means a payload is larger than MaxPayload.
	ErrPayloadTooLarge = errors.New("n9m: payload larger than 65535 bytes")

	// ErrFrameTooLarge means a frame header declares a payload larger than
	// MaxReadPayload.
	ErrFrameTooLarge = errors.New("n9m: frame payload larger than MaxReadPayload")
)

// AppendFrame builds a JSON frame (type 0x0000), appending payload, with its header,
// to dst and returning the extended slice. It ignores the type: the type bytes are
// left zero.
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

// ParseFrame reads one frame from the front of buf, treating it as a JSON frame
// (type 0x0000): it ignores the type bytes. The returned payload aliases buf, and n
// is how many bytes the frame took, so the next frame starts at buf[n:].
func ParseFrame(buf []byte) (payload []byte, n int, err error) {
	if len(buf) < HeaderLen {
		return nil, 0, ErrShortFrame
	}
	if buf[0] != markerByte || buf[8] != typeByte {
		return nil, 0, ErrHeader
	}
	length := int(buf[5])<<16 | int(buf[6])<<8 | int(buf[7])
	if length > MaxReadPayload {
		return nil, 0, fmt.Errorf("%w: length %d", ErrFrameTooLarge, length)
	}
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

// Header returns the 12-byte header of the last frame Next read, with the payload that
// followed it. It aliases the reader's own header and is overwritten by the next call to
// Next; copy it to keep it. Before the first call it is all zeroes.
func (fr *FrameReader) Header() []byte { return fr.header[:] }

// Type returns the frame type from bytes 1..2 of the last header Next read.
func (fr *FrameReader) Type() FrameType {
	return FrameType(binary.BigEndian.Uint16(fr.header[1:3]))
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
	length := int(fr.header[5])<<16 | int(fr.header[6])<<8 | int(fr.header[7])
	if length > MaxReadPayload {
		return nil, fmt.Errorf("%w: length %d", ErrFrameTooLarge, length)
	}
	if cap(fr.buf) < length {
		fr.buf = make([]byte, length)
	}
	payload := fr.buf[:length]
	if _, err := io.ReadFull(fr.r, payload); err != nil {
		return nil, err
	}
	return payload, nil
}
