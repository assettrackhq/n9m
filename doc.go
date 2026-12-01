// Package n9m implements N9M, the native protocol of Streamax mobile DVRs: JSON
// messages behind a fixed twelve-byte header, as data.
//
// Nothing here opens a socket. A FrameReader takes frames off a connection you own,
// Parse turns a frame's payload into a Message, and the typed decoders turn a Message
// into a counting event, a telemetry report or a channel configuration. The Ack* and
// command builders produce the exact JSON the firmware was observed to accept.
// Subpackage annexb splits the media channel's H.264 elementary stream.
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
// and keep the port off the public internet.
package n9m
