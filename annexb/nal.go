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

// Type returns the NAL unit type of a unit produced by a Splitter, and whether the
// unit began with a start code at all. Both the three-byte and the four-byte start
// code are accepted.
func Type(nal []byte) (uint8, bool) {
	switch {
	case len(nal) > 3 && nal[0] == 0 && nal[1] == 0 && nal[2] == 1:
		return nal[3] & 0x1f, true
	case len(nal) > 4 && nal[0] == 0 && nal[1] == 0 && nal[2] == 0 && nal[3] == 1:
		return nal[4] & 0x1f, true
	}
	return 0, false
}

// IsPicture reports whether a unit of this type carries a picture, which is what
// counting frames and driving a presentation clock go by. Parameter sets do not.
func IsPicture(t uint8) bool { return t == TypeSlice || t == TypeIDR }

// IsKeyframe reports whether a unit of this type can start a decode. One key frame
// per session was observed on one model only; an AD Plus 2.0 sends one about every 15
// pictures inside one connection.
func IsKeyframe(t uint8) bool { return t == TypeIDR }
