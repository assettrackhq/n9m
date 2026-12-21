# n9m — the Streamax MDVR protocol in Go

[![Go Reference](https://pkg.go.dev/badge/github.com/assettrackhq/n9m.svg)](https://pkg.go.dev/github.com/assettrackhq/n9m)
[![CI](https://github.com/assettrackhq/n9m/actions/workflows/ci.yml/badge.svg)](https://github.com/assettrackhq/n9m/actions/workflows/ci.yml)
[![Licence](https://img.shields.io/badge/licence-Apache--2.0-blue.svg)](LICENSE)

N9M is what a Streamax mobile DVR speaks to its platform: JSON over TCP behind a fixed
12-byte binary header. The name is the device's own — the recorder's menu calls it N9M,
Wialon lists it under that name, and Traccar forks carry an `N9m` decoder. Streamax
publishes nothing: the download page offers an ActiveX installer, and the Ceiba OpenAPI
is the platform's HTTP API, not the wire.

This library is that protocol in Go, with no dependencies: framing, the envelope and its
two anomalies, the message catalogue, counting events, telemetry, channel configuration,
byte-exact acknowledgements and commands, and a media reader that handles both raw
Annex-B and the framed pictures an AD Plus 2.0 sends. No sockets and no transcoding — the
connection, the device registry and the storage stay the application's.
[docs/PROTOCOL.md](docs/PROTOCOL.md) is the write-up it was built from: framing, the
catalogue, and the firmware habits that decide a server's design.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/img/frame-dark.svg">
    <img alt="The N9M frame: a constant 0x08, five reserved bytes, the payload length as a big-endian uint16, the 0x52 marker, three reserved bytes, then JSON of exactly that length" src="docs/img/frame-light.svg">
  </picture>
</p>

```bash
go get github.com/assettrackhq/n9m
```

```go
frames := n9m.NewFrameReader(conn)
for {
	payload, err := frames.Next()
	if err != nil {
		return err
	}
	m, err := n9m.Parse(payload)
	if errors.Is(err, n9m.ErrNotJSON) {
		continue // the control channel carries binary pings too
	} else if err != nil {
		return err
	}

	switch m.Kind() {
	case n9m.KindConnect:
		send(conn, n9m.AckConnect(m.Session))
	case n9m.KindKeepalive:
		send(conn, n9m.AckKeepalive(m.Session))
	case n9m.KindCounting:
		event, err := m.Counting(deviceZone)
		if err != nil {
			return err
		}
		send(conn, n9m.AckCounting(m.Session, event.CmdNo))
		// The device sends delivered events again after a reconnect.
		if !seen[event.Fingerprint()] {
			seen[event.Fingerprint()] = true
			log.Printf("%d on, %d off at the %s door", event.On, event.Off, event.Door())
		}
	}
}
```

The whole example, acknowledgements and all, is in [example_test.go](example_test.go).

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/img/session-dark.svg">
    <img alt="An N9M session: CONNECT answered with ERRORCODE 0, the server asking for the channel configuration with question marks, keepalives, telemetry carrying only a TASKID, and a counting event when a door opens" src="docs/img/session-light.svg">
  </picture>
</p>

## Two servers on one recorder

A Streamax recorder is configured with two platform servers. On the bus recorders the
first captures came from, **positions do not come over N9M**: the N9M slot carries
counting, video and hardware telemetry, and the continuous GPS and ignition arrive on the
second slot as JT/T 808, which is [assettrackhq/jt808](https://github.com/assettrackhq/jt808).
An AD Plus 2.0 sends them over N9M as well — a binary position frame every 30 seconds,
ignition with a position, and alarms with theirs — which `DecodeBinaryPosition`,
`IOStatus` and `Alarm` read. Where both slots are used, a vehicle has two identities — a
`DSNO` here, an 808 device id there — and joining them is the platform's job. The JT/T 808 bus-dispatch extension some Streamax devices speak is an 808 dialect and
belongs in that repository too, not here.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/img/channels-dark.svg">
    <img alt="A recorder is configured with two servers: N9M carries counting, video and hardware telemetry, while JT/T 808 on the second slot carries the continuous GPS and ignition, so a vehicle has two identities a platform has to join" src="docs/img/channels-light.svg">
  </picture>
</p>

`CONNECT` carries a serial number and nothing else, so there is no authentication to
implement. Treat a `DSNO` as an identifier, never as proof, and keep the access control
above this library.

The library parses bytes; it does not own the socket, so these belong to the code that does:

- Set a read deadline on every connection and move it forward as frames arrive. A peer
  that connects and says nothing otherwise holds a goroutine and a file descriptor
  for ever.
- `recover()` per connection, so a bug in one handler does not take the process down
  with every other recorder on it.
- Refuse an unknown `DSNO` before doing any work for the connection: check it against
  your allow-list straight after `CONNECT`, before allocating per-device state. `DSNO()`
  only guarantees the shape (at most `MaxDSNOLen` characters of visible ASCII), and
  `ParseCreateStream` the same for stream names (`MaxStreamNameLen`), so neither can carry
  a control character into a log line, and both still have to be looked up.

## Layout

```
.
├── *.go              package n9m — framing, the envelope, messages, commands
├── annexb/           the media channel's payload: H.264 NAL units
├── cmd/fake-mdvr/    a DVR that does not exist, for testing a server
├── testdata/         golden samples, the shapes from the captures
├── docs/
│   ├── PROTOCOL.md   the write-up: framing, the catalogue, the firmware habits
│   └── img/          the diagrams in this README
└── .github/          CI, the issue templates, contributing and security
```

## Packages

| Package | What is in it |
|---|---|
| `n9m` | Framing, the envelope and its two anomalies, the message catalogue, counting events with their deduplication fingerprint, alarms, ignition and positions (JSON and the binary frame), connect details, telemetry, channel configuration, stream names, byte-exact acknowledgements and commands, and `MediaReader` for both forms of the media channel. No sockets. |
| `n9m/annexb` | The raw media channel's payload: splitting H.264 into NAL units across read boundaries, reading their types, and synthesizing the presentation clock the protocol does not send. |

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/img/media-dark.svg">
    <img alt="The media channel: the device dials the port itself, the first frame carries a JSON handshake behind the same 12-byte header, then H.264 pictures either raw Annex-B or in framed type 0x0200 (live) or 0x0400 (playback) messages, and the presentation clock has to be synthesized from a picture count and the frame rate" src="docs/img/media-light.svg">
  </picture>
</p>

## The media channel

After the `CREATESTREAM` handshake a recorder sends video in one of two forms. The
earlier capture is raw Annex-B with no wrapper. A 12-byte N9M frame with a media type
carries one picture: the type is `0x0200` plus the 0-based camera index in its low byte
(`0x0200` for camera 1, `0x0201` for camera 2), and the header's payload length is a
24-bit field. Each payload starts with a 4-byte tag — byte 0 is the 0-based camera index
(0..31), followed by `'2' 'd' 'c'` for a key-frame picture, `'3' 'd' 'c'` for any other
picture, or `'4' 'd' 'c'` for a fixed-size non-picture frame the reader skips — followed
by a 24-bit little-endian length `N` in bytes 4..6; the last `N` bytes of the payload are
the picture's Annex-B, and the bytes between are device metadata and are skipped. Byte 7
and the rest of the sub-header vary and are unknown. Key frames arrived about every 15
pictures inside one connection; the one-keyframe-per-session observation holds only for
the earlier model.

The frame type is `0x0200` plus the camera index for live video and `0x0400` plus the
camera index for playback video (`0x0400` for camera 1, up to `0x041f`); playback's
low-byte camera numbering is assumed by analogy with live, since playback captures so
far showed only the first camera. The payload tags and 24-bit length are the same in
both.

`n9m.NewMediaReader` peeks the first bytes, reads either form, and returns each picture
as `MediaPicture{Key, Channel, AnnexB}`, skipping and counting non-picture frames in
framed mode.

## Commands

| Command | What it is for |
|---|---|
| `cmd/fake-mdvr` | A DVR that does not exist. It connects, keeps alive, reports telemetry, sends counting events, and opens media connections when asked for video — and every firmware habit from docs/PROTOCOL.md is a flag, so a server can be held against TASK FULL, a burned task slot, resent events, one keyframe per session on the earlier model and playback faster than real time, on purpose. |

```bash
go run ./cmd/fake-mdvr -server 127.0.0.1:21083 -counting 5s
go run ./cmd/fake-mdvr -server 127.0.0.1:21083 -task-full
go run ./cmd/fake-mdvr -server 127.0.0.1:21083 -counting 5s -resend -reconnect 10s
```

The video it sends is structurally real and not decodable: real start codes, parameter
sets, one keyframe, then pictures, with filler for bodies. It exercises a server's
splitting and timing, not a decoder.

## Confirmed and unconfirmed

This was written from someone else's captures, not from hardware we own, and the
difference is marked rather than smoothed over. Doc comments say when a field or a value
is unconfirmed, and docs/PROTOCOL.md ends with the full list of both. A capture that settles
one of them is the most useful thing anyone can send.

## Ownership of bytes

`FrameReader.Next` returns a slice of its own buffer, valid until the next call. Copy what
you keep. Everything a `Message` hands back is either a copy or a decoded value, so a
decoded event outlives the read it came from. `annexb.Splitter.Next` is the same rule as
the frame reader: the unit is valid until the next call, and so is
`MediaReader.Next`'s `MediaPicture.AnnexB`.

## Correctness

Golden samples under `testdata/` are the shapes from the captures, replayed through the
framing and the decoders, with a test that fails if a sample is added without being
classified. The acknowledgements and commands are compared against the exact strings the
devices were observed to accept, field order included, and a session id that tries to
escape its JSON is a test of its own.

Three fuzz targets cover the exposed surfaces — the frame header, the envelope and every
decoder behind it, and the splitter — because the media port accepts whatever arrives.

`cmd/fake-mdvr` is tested too, against an in-process server: it has to connect, report, be
acknowledged, open a media connection with parameter sets and a keyframe, and refuse a
second video request while the first one holds the task slot.

There is no conformance module here, unlike jt808. There is no second Go implementation of
N9M to check against, so the samples and the simulator are what there is until a device or
another capture turns up.

```bash
go test ./...
go test -run '^$' -fuzz '^FuzzParse$' -fuzztime 30s .
```

## Getting the video into your own software

This package reads the Streamax N9M protocol; it is a library, not a server you can point
cameras at. The shortest working route today is the recorder's JT/T 808 server slot:
terminate it yourself with [jt808](https://github.com/assettrackhq/jt808), or send it to a
hosted gateway such as FleetSight (built on jt808, in early access, $3 a camera a month)
and read events, clips and vehicles over an HTTP API with alert webhooks.
Both routes, with the endpoints and webhook events, are laid out at
https://fleetsight.app/developers/.

A third route: run the whole platform yourself.
[fleetsight](https://github.com/assettrackhq/fleetsight) terminates JT/T 808, JT/T 1078 and
T/JSATL12 on one VM with Postgres and a web console with live video, alarm clips and trips,
AGPL-3.0.

## Licence

Apache-2.0.
