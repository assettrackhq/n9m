package n9m

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/assettrackhq/n9m/annexb"
)

// A MediaPicture is one picture from the media connection: its Annex-B bytes,
// whether it is a key frame, and which camera it came from.
type MediaPicture struct {
	// Key reports whether the picture can start a decode. In framed mode it comes
	// from the picture tag; in raw mode from a key NAL unit in the picture.
	Key bool

	// Channel is the 1-based camera number from the framed picture tag. It is zero
	// in raw mode, where the stream carries no camera field.
	Channel int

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

	// ErrMediaTag means a media payload does not begin with a known picture tag.
	ErrMediaTag = errors.New("n9m: unknown media picture tag")

	// ErrMediaLength means a media payload is too short for its sub-header, or its
	// 24-bit picture length is zero or runs past the end of the payload.
	ErrMediaLength = errors.New("n9m: media picture length out of range")

	// ErrMediaAnnexB means a media picture does not start with an Annex-B start
	// code.
	ErrMediaAnnexB = errors.New("n9m: media picture is not Annex-B")
)

// MediaReader reads the media connection after the CREATESTREAM handshake. It
// handles both forms devices send:
//
//   - Raw mode: an Annex-B elementary stream straight after the handshake, as the
//     earlier model sends it. NAL units are split with annexb.Splitter and grouped
//     into pictures: parameter sets and other non-picture units go with the picture
//     that follows them, and Key is set when that picture carries a key NAL unit
//     (H.264 IDR or H.265 IRAP). At a clean end of input the final buffered NAL
//     unit is delivered before io.EOF.
//   - Framed mode: a sequence of ordinary 12-byte N9M frames with a media type, one
//     per picture. The media frame type is 0x0200 plus the 0-based camera index in
//     its low byte (0x0200 for camera 1, 0x0201 for camera 2, up to 0x021f). Each
//     payload starts with a 4-byte tag: byte 0 is the 0-based camera index (0..31),
//     followed by '2' 'd' 'c' for a key picture, '3' 'd' 'c' for any other, or
//     '4' 'd' 'c' for a fixed-size non-picture frame that is skipped. Bytes 4..6 are
//     a 24-bit little-endian length N; the last N bytes of the payload are the
//     picture's Annex-B. The bytes between are device metadata (overlay boxes, a
//     text block) and are skipped. Byte 7 and the rest of the sub-header vary and
//     are unknown.
//
// A framed payload length is a 24-bit field, so a framed payload can be larger than
// 65535 bytes. In raw mode the splitter's DefaultLimit applies to one NAL unit.
type MediaReader struct {
	br   *bufio.Reader
	mode mediaMode

	fr       *FrameReader
	splitter annexb.Splitter
	chunk    [4096]byte
	raw      []byte
	rawKey   bool
	rawCodec rawCodec
	readErr  error

	skipped int
}

type mediaMode uint8

const (
	mediaModeUnknown mediaMode = iota
	mediaModeFramed
	mediaModeRaw
)

type rawCodec uint8

const (
	rawCodecUnknown rawCodec = iota
	rawCodecH264
	rawCodecH265
)

// NewMediaReader wraps r and reads either form of the media channel from it. The
// mode is chosen on the first call to Next by peeking at the first bytes.
func NewMediaReader(r io.Reader) *MediaReader {
	return &MediaReader{br: bufio.NewReader(r)}
}

// Skipped returns how many frames in framed mode were not pictures and had their
// payload skipped: frames of another type, and non-picture media frames. It is
// always zero in raw mode.
func (mr *MediaReader) Skipped() int { return mr.skipped }

// Next returns the next picture. At the end of the stream it returns io.EOF. A
// framed payload that is malformed is an error; non-picture media payloads are
// skipped.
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
		if !isMediaFrameType(mr.fr.Type()) {
			mr.skipped++
			continue
		}
		pic, picture, err := parseMediaPayload(payload)
		if err != nil {
			return MediaPicture{}, err
		}
		if !picture {
			mr.skipped++
			continue
		}
		return pic, nil
	}
}

func isMediaFrameType(t FrameType) bool {
	return t >= FrameTypeMedia && t <= FrameTypeMedia+maxCameraIndex
}

const maxCameraIndex = 31

func parseMediaPayload(payload []byte) (MediaPicture, bool, error) {
	if len(payload) < 4 {
		return MediaPicture{}, false, fmt.Errorf("%w: payload is %d bytes, want at least 4", ErrMediaLength, len(payload))
	}
	tag := payload[:4]
	camera := int(tag[0])
	if camera > maxCameraIndex {
		return MediaPicture{}, false, fmt.Errorf("%w: % x", ErrMediaTag, tag)
	}
	if tag[1] == '4' && tag[2] == 'd' && tag[3] == 'c' {
		return MediaPicture{}, false, nil
	}
	var key bool
	switch {
	case tag[1] == '2' && tag[2] == 'd' && tag[3] == 'c':
		key = true
	case tag[1] == '3' && tag[2] == 'd' && tag[3] == 'c':
	default:
		return MediaPicture{}, false, fmt.Errorf("%w: % x", ErrMediaTag, tag)
	}
	if len(payload) < mediaSubHeaderLen {
		return MediaPicture{}, false, fmt.Errorf("%w: payload is %d bytes, want at least %d", ErrMediaLength, len(payload), mediaSubHeaderLen)
	}
	n := int(payload[4]) | int(payload[5])<<8 | int(payload[6])<<16
	if n == 0 || n > len(payload)-mediaSubHeaderLen {
		return MediaPicture{}, false, fmt.Errorf("%w: picture length %d in %d-byte payload", ErrMediaLength, n, len(payload))
	}
	annex := payload[len(payload)-n:]
	if !hasStartCode(annex) {
		return MediaPicture{}, false, fmt.Errorf("%w: picture starts % x", ErrMediaAnnexB, annex[:min(len(annex), 4)])
	}
	return MediaPicture{Key: key, Channel: camera + 1, AnnexB: annex}, true, nil
}

func (mr *MediaReader) addRawUnit(unit []byte) (MediaPicture, bool) {
	off, ok := annexbHeaderOffset(unit)
	if !ok {
		return MediaPicture{}, false
	}
	if mr.rawCodec == rawCodecUnknown {
		mr.rawCodec = detectRawCodec(unit, off)
	}
	var typ uint8
	var key, picture bool
	switch mr.rawCodec {
	case rawCodecH265:
		typ = (unit[off] >> 1) & 0x3f
		key = annexb.IsKeyframe(typ)
		picture = annexb.IsPictureH265(typ)
	default:
		typ, ok = annexb.Type(unit)
		if !ok {
			return MediaPicture{}, false
		}
		key = annexb.IsKeyframe(typ)
		picture = annexb.IsPicture(typ)
	}
	mr.raw = append(mr.raw, unit...)
	if key {
		mr.rawKey = true
	}
	if !picture {
		return MediaPicture{}, false
	}
	pic := MediaPicture{Key: mr.rawKey, AnnexB: mr.raw}
	mr.raw = mr.raw[:0]
	mr.rawKey = false
	return pic, true
}

func annexbHeaderOffset(unit []byte) (int, bool) {
	switch {
	case len(unit) > 4 && unit[0] == 0 && unit[1] == 0 && unit[2] == 0 && unit[3] == 1:
		return 4, true
	case len(unit) > 3 && unit[0] == 0 && unit[1] == 0 && unit[2] == 1:
		return 3, true
	}
	return 0, false
}

// detectRawCodec settles the codec of a raw stream from its parameter sets. H.264
// SPS is checked first; H.265 is only accepted for a base-layer VPS, SPS or PPS
// with a second header byte of 0x01, so H.264 slices that share those header bytes
// are not mistaken for H.265.
func detectRawCodec(unit []byte, off int) rawCodec {
	if off >= len(unit) {
		return rawCodecUnknown
	}
	b := unit[off]
	if b&0x80 == 0 && b&0x1f == annexb.TypeSPS {
		return rawCodecH264
	}
	t := (b >> 1) & 0x3f
	if (t == 32 || t == 33 || t == 34) && off+1 < len(unit) && unit[off+1] == 0x01 {
		return rawCodecH265
	}
	return rawCodecUnknown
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
