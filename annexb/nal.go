package annexb

// NAL unit types the media channel sends. In the raw capture the session carried a
// parameter set pair followed by one IDR and then non-IDR slices, and nothing else;
// on an AD Plus 2.0 a key picture with its parameter sets arrives about every 15
// pictures inside one connection.
const (
	TypeSlice = 1 // a non-IDR picture
	TypeIDR   = 5 // a keyframe
	TypeSPS   = 7 // sequence parameter set
	TypePPS   = 8 // picture parameter set
)

// Type returns the NAL unit type of an H.264 unit produced by a Splitter, and
// whether the unit began with a start code at all. Both the three-byte and the
// four-byte start code are accepted.
func Type(nal []byte) (uint8, bool) {
	switch {
	case len(nal) > 3 && nal[0] == 0 && nal[1] == 0 && nal[2] == 1:
		return nal[3] & 0x1f, true
	case len(nal) > 4 && nal[0] == 0 && nal[1] == 0 && nal[2] == 0 && nal[3] == 1:
		return nal[4] & 0x1f, true
	}
	return 0, false
}

// TypeH265 returns the 6-bit NAL unit type of an H.265 unit produced by a
// Splitter, and whether the unit began with a start code at all.
func TypeH265(nal []byte) (uint8, bool) {
	switch {
	case len(nal) > 3 && nal[0] == 0 && nal[1] == 0 && nal[2] == 1:
		return (nal[3] >> 1) & 0x3f, true
	case len(nal) > 4 && nal[0] == 0 && nal[1] == 0 && nal[2] == 0 && nal[3] == 1:
		return (nal[4] >> 1) & 0x3f, true
	}
	return 0, false
}

// IsPicture reports whether an H.264 unit of this type carries a picture, which
// is what counting frames and driving a presentation clock go by. Parameter sets
// do not.
func IsPicture(t uint8) bool { return t == TypeSlice || t == TypeIDR }

// IsPictureH265 reports whether an H.265 unit of this type carries a picture.
// Types 0..9 are ordinary pictures and 16..21 are IRAP pictures; parameter sets
// start at 32.
func IsPictureH265(t uint8) bool { return t <= 9 || (t >= 16 && t <= 21) }

// IsKeyframe reports whether a NAL unit type can start a decode: H.264 IDR (5)
// or an H.265 IRAP unit (types 16..21). One key frame per session was observed
// on one model only; another repeats a key frame about every 15 pictures inside
// one connection.
func IsKeyframe(t uint8) bool { return t == TypeIDR || (t >= 16 && t <= 21) }
