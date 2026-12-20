package n9m

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/assettrackhq/n9m/annexb"
)

// A MediaPicture is one picture from the media connection: its H.264 Annex-B bytes
// and whether it is a key frame.
type MediaPicture struct {
	// Key reports whether the picture can start a decode. In framed mode it comes
	// from the picture tag; in raw mode from an IDR NAL unit in the picture.
	Key bool

	// AnnexB is the picture as Annex-B, start code included. It aliases the
	// reader's buffer and stays valid only until the next call to MediaReader.Next;
	// copy it to keep it.
	AnnexB []byte
}

// Errors returned by MediaReader.Next for input that is not a media stream.
var (
	// ErrMediaHeader means the stream starts with neither an N9M frame header nor an
	// Annex-B start code.
	ErrMediaHeader = errors.New("n9m: media stream is neither framed nor Annex-B")

	// ErrMediaTag means a 0x0200 payload does not begin with a known picture tag.
	ErrMediaTag = errors.New("n9m: unknown media picture tag")

	// ErrMediaLength means a 0x0200 payload is too short for its sub-header, or its
	// 24-bit picture length is zero or runs past the end of the payload.
	ErrMediaLength = errors.New("n9m: media picture length out of range")

	// ErrMediaAnnexB means a 0x0200 picture does not start with an Annex-B start
	// code.
	ErrMediaAnnexB = errors.New("n9m: media picture is not Annex-B")
)

// MediaReader reads the media connection after the CREATESTREAM handshake. It
// handles both forms devices send:
//
//   - Raw mode: an Annex-B elementary stream straight after the handshake, as the
//     earlier model sends it. NAL units are split with annexb.Splitter and grouped
//     into pictures: parameter sets and other non-picture units go with the picture
//     that follows them, and Key is set when that picture carries an IDR. At a clean
//     end of input the final buffered NAL unit is delivered before io.EOF.
//   - Framed mode: a sequence of ordinary 12-byte N9M frames with type 0x0200, one
//     per picture, as an AD Plus 2.0 sends. Each payload starts with a 4-byte tag:
//     0x00 '2' 'd' 'c' for a key picture and 0x00 '3' 'd' 'c' for any other. Bytes
//     4..6 are a 24-bit little-endian length N; the last N bytes of the payload are
//     the picture's Annex-B. The bytes between are device metadata (overlay boxes, a
//     text block) and are skipped. Byte 7 and the rest of the sub-header vary and
//     are unknown.
//
// The payload length in a framed header is a uint16, so a framed payload is at most
// 65535 bytes. In raw mode the splitter's DefaultLimit applies to one NAL unit.
type MediaReader struct {
	br   *bufio.Reader
	mode mediaMode

	fr       *FrameReader
	splitter annexb.Splitter
	chunk    [4096]byte
	raw      []byte
	rawKey   bool
	readErr  error

	skipped int
}

type mediaMode uint8

const (
	mediaModeUnknown mediaMode = iota
	mediaModeFramed
	mediaModeRaw
)

// NewMediaReader wraps r and reads either form of the media channel from it. The
// mode is chosen on the first call to Next by peeking at the first bytes.
func NewMediaReader(r io.Reader) *MediaReader {
	return &MediaReader{br: bufio.NewReader(r)}
}

// Skipped returns how many frames in framed mode were not type 0x0200 and had their
// payload skipped. It is always zero in raw mode.
func (mr *MediaReader) Skipped() int { return mr.skipped }

// Next returns the next picture. At the end of the stream it returns io.EOF. A
// framed payload that is not valid H.264 or is malformed is an error.
func (mr *MediaReader) Next() (MediaPicture, error) {
	if err := mr.detect(); err != nil {
		return MediaPicture{}, err
	}
	if mr.mode == mediaModeRaw {
		return mr.nextRaw()
	}
	return mr.nextFramed()
}

func (mr *MediaReader) detect() error {
	if mr.mode != mediaModeUnknown {
		return nil
	}
	b, err := mr.br.Peek(HeaderLen)
	if len(b) == 0 {
		if err != nil {
			return err
		}
		return io.ErrUnexpectedEOF
	}
	switch {
	case hasStartCode(b):
		mr.mode = mediaModeRaw
		return nil
	case b[0] == markerByte:
		if len(b) < HeaderLen {
			if err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			return io.ErrUnexpectedEOF
		}
		if b[8] != typeByte {
			return ErrHeader
		}
		mr.mode = mediaModeFramed
		mr.fr = NewFrameReader(mr.br)
		return nil
	case err != nil && !errors.Is(err, io.EOF):
		return err
	}
	return ErrMediaHeader
}

func (mr *MediaReader) nextFramed() (MediaPicture, error) {
	for {
		payload, err := mr.fr.Next()
		if err != nil {
			return MediaPicture{}, err
		}
		if mr.fr.Type() != FrameTypeMedia {
			mr.skipped++
			continue
		}
		return parseMediaPayload(payload)
	}
}

func parseMediaPayload(payload []byte) (MediaPicture, error) {
	if len(payload) < mediaSubHeaderLen {
		return MediaPicture{}, fmt.Errorf("%w: payload is %d bytes, want at least %d", ErrMediaLength, len(payload), mediaSubHeaderLen)
	}
	tag := payload[:4]
	var key bool
	switch {
	case bytes.Equal(tag, []byte{0x00, '2', 'd', 'c'}):
		key = true
	case bytes.Equal(tag, []byte{0x00, '3', 'd', 'c'}):
	default:
		return MediaPicture{}, fmt.Errorf("%w: % x", ErrMediaTag, tag)
	}
	n := int(payload[4]) | int(payload[5])<<8 | int(payload[6])<<16
	if n == 0 || n > len(payload)-mediaSubHeaderLen {
		return MediaPicture{}, fmt.Errorf("%w: picture length %d in %d-byte payload", ErrMediaLength, n, len(payload))
	}
	annex := payload[len(payload)-n:]
	if !hasStartCode(annex) {
		return MediaPicture{}, fmt.Errorf("%w: picture starts % x", ErrMediaAnnexB, annex[:min(len(annex), 4)])
	}
	return MediaPicture{Key: key, AnnexB: annex}, nil
}

func (mr *MediaReader) addRawUnit(unit []byte) (MediaPicture, bool) {
	typ, ok := annexb.Type(unit)
	if !ok {
		return MediaPicture{}, false
	}
	mr.raw = append(mr.raw, unit...)
	if annexb.IsKeyframe(typ) {
		mr.rawKey = true
	}
	if !annexb.IsPicture(typ) {
		return MediaPicture{}, false
	}
	pic := MediaPicture{Key: mr.rawKey, AnnexB: mr.raw}
	mr.raw = mr.raw[:0]
	mr.rawKey = false
	return pic, true
}

func (mr *MediaReader) nextRaw() (MediaPicture, error) {
	for {
		for {
			unit, ok := mr.splitter.Next()
			if !ok && mr.readErr == io.EOF {
				unit, ok = mr.splitter.Flush()
			}
			if !ok {
				break
			}
			if pic, ok := mr.addRawUnit(unit); ok {
				return pic, nil
			}
		}
		if err := mr.splitter.Err(); err != nil {
			return MediaPicture{}, err
		}
		if mr.readErr != nil {
			return MediaPicture{}, mr.readErr
		}
		n, err := mr.br.Read(mr.chunk[:])
		if n > 0 {
			if _, werr := mr.splitter.Write(mr.chunk[:n]); werr != nil {
				return MediaPicture{}, werr
			}
		}
		if err != nil {
			mr.readErr = err
		}
	}
}

const mediaSubHeaderLen = 4 + 3

func hasStartCode(b []byte) bool {
	return bytes.HasPrefix(b, []byte{0x00, 0x00, 0x00, 0x01}) ||
		bytes.HasPrefix(b, []byte{0x00, 0x00, 0x01})
}
