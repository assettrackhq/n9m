// Package n9m implements N9M, the native protocol of Streamax mobile DVRs: JSON
// messages behind a fixed twelve-byte header, as data.
//
// Nothing here opens a socket. A FrameReader takes frames off a connection you own,
// Parse turns a frame's payload into a Message, and the typed decoders turn a Message
// into a counting event, a telemetry report or a channel configuration. The Ack* and
// command builders produce the exact JSON the firmware was observed to accept.
// MediaReader reads the media channel after the handshake, both the raw Annex-B
// stream one model sends and the framed 0x0200 pictures an AD Plus 2.0 sends.
// Subpackage annexb splits the raw H.264 stream into NAL units.
//
// # Ownership of bytes
//
// FrameReader.Next returns a payload that aliases the reader's own buffer and stays
// valid only until the next call. Message.Raw aliases that payload; Parameter and
// Response are copies, so a decoded message outlives the frame it came from. Copy a
// payload you want to keep.
//
// # What is confirmed
//
// This library is written from captured traffic, not from a vendor specification —
// Streamax publishes none. docs/PROTOCOL.md says which fields were seen on real devices
// and which are guesses carried over from third-party documentation. Everything
// marked unconfirmed there is unconfirmed here too, and the doc comment on each such
// identifier says so.
//
// # Identity
//
// A device identifies itself with DSNO, its serial number, in CONNECT. That is the
// whole authentication: anyone who knows a serial can present it. Keep an allow-list
// and keep the port off the public internet. DSNO and ParseCreateStream check the shape
// of what they return (bounded length, visible ASCII) and nothing more.
//
// # Serving connections
//
// The package never touches a socket, so what keeps a server alive is the caller's:
//
//   - set a read deadline on every connection and extend it as frames arrive;
//   - recover() in the goroutine that serves each connection;
//   - refuse an unknown DSNO right after CONNECT, before doing any work for it.
//
// # Values that are rejected
//
// A value a device cannot have sent is an error, not a clamped or zero value: a time
// outside MinYear..MaxYear or one whose fields are not a real date, a coordinate that is
// not finite or lies outside ±90 and ±180 degrees, a negative counter, and a counting
// event with no CMDNO, no UPP and DOWNP, or no time.
package n9m
