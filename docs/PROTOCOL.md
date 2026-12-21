# N9M — the Streamax MDVR protocol

N9M is the native protocol of Streamax MDVRs: JSON over TCP behind a fixed 12-byte binary
header. The name is the device's own — it is what the DVR's own menu calls it, and what
Wialon lists it as.

Streamax publishes nothing. Its download page carries an ActiveX installer, and the Ceiba
OpenAPI is the platform's HTTP API, not the wire. What follows was written from two open
sources and is the reason this repository exists:

| Source | Licence | What it gives |
|---|---|---|
| [`itguinlab-maker/traccar-personalizado`](https://github.com/itguinlab-maker/traccar-personalizado), the `N9m*` files | Apache-2.0 | A working decoder, encoder and media channel, annotated with what its author confirmed against a real device on 17–19 August 2026 |
| `lishewen/Streamax.Protocol` | MIT | A C# implementation of the JT/T 808 bus extension (`0x0B01`–`0x0B0D`, `0x8B01`–`0x8B06`, extra `0x0200` fields) |
| 《城市公共交通智能化应用示范工程技术要求 第5部分》, December 2015 | Public Chinese standard | The text the "Streamax extension" above actually implements |

Dates below are that author's captures, not ours. This library was written from the
described behaviour rather than translated from the code, and the behaviour is marked
confirmed or unconfirmed throughout. Nothing here was verified against hardware by us.

The JT/T 808 bus extension is not part of N9M and is not in this repository. It belongs
next to the other 808 dialects, in [assettrackhq/jt808](https://github.com/assettrackhq/jt808).

## Two channels on one device

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="img/channels-dark.svg">
    <img alt="Two servers on one recorder: N9M carries counting, video and hardware telemetry, JT/T 808 carries the continuous GPS and ignition, and the media channel is a third port the device dials itself" src="img/channels-light.svg">
  </picture>
</p>

A DVR is configured with two independent servers, and they are two different protocols on
two ports:

| | Server 1 — N9M | Server 2 — JT/T 808 |
|---|---|---|
| Carries | passenger counting, video (live and playback), hardware telemetry | continuous GPS, ignition |
| Format | JSON over TCP | binary JT/T 808 |
| TLS | not used | often mandatory on factory firmware; without it the connection silently never comes up |
| Identity | `DSNO`, the serial number, e.g. `00E4006A50` | terminal number, as in 808 |
| Port | the server's choice: Wialon 21380, Navixy 47637, the reference implementation 21083 | the reference implementation 6556 with TLS |

A third port is the N9M media channel. The device dials it itself, at the address the
server put in the command.

Whether positions come over N9M depends on the device. On the bus recorders the first
captures came from they do not: counting events carry their own fix at the moment the door
opened, and everything else needs the 808 channel. An AD Plus 2.0 does send them over N9M,
in three places: a binary position frame every 30 seconds, `DEVEMM / UPDATEIOSTATUS` with
ignition and a position, and the position on every alarm (see "AD Plus 2.0" below). Where
both servers are set up, a vehicle is identified by two keys — `DSNO` here, the terminal
number there — and a platform has to join them.

## Framing

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="img/frame-dark.svg">
    <img alt="The frame: a constant 0x08, five reserved bytes, the payload length as a big-endian uint16, the 0x52 marker, three reserved bytes, then JSON of exactly that length" src="img/frame-light.svg">
  </picture>
</p>

A fixed 12-byte header, then JSON of exactly the declared length.

```
offset  size  value
0       1     0x08            constant
1..2    2     uint16 BE       frame type, 0x0000 for JSON
3..4    2     0x00            reserved
5..7    3     uint24 BE       length of the payload, header excluded
8       1     0x52 ('R')      constant marker
9..11   3     0x00            reserved
12..    N     payload         exactly N bytes; JSON for type 0x0000, a trailing
                              '\n' is optional
```

So a 78-byte message starts `08 00 00 00 00 00 00 4e 52 00 00 00`. The length covers the
JSON only. JSON messages fit in 16 bits, capping them at 65535 bytes; media pictures use
the third byte and can be larger.

Confirmed by byte-level comparison of three independent real samples, two from the device
and one from a server.

Two things a decoder has to survive:

- **A valid header does not mean JSON inside.** Non-JSON binary ping frames were seen on
  the control channel. The reference drops anything whose first character is not `{`, and
  so does this library: `Parse` returns `ErrNotJSON`, which is not a framing error.
- The same header is used for the **first** frame of a media connection, the handshake.
  On the earlier capture everything after it on that connection is raw video with no
  headers at all; an AD Plus 2.0 keeps sending 12-byte headers with type `0x02 0x00`
  around each picture (0x0200 live or 0x0400 playback; see "The media channel").

## The envelope

```json
{"MODULE":"...","OPERATION":"...","PARAMETER":{...},"SESSION":"..."}
```

- `MODULE` and `OPERATION` address the message. The modules seen are `CERTIFICATE`,
  `DEVEMM`, `MEDIASTREAMMODEL`, `STORM` and `CONFIGMODEL`.
- `PARAMETER` is the body of a request or an event.
- `RESPONSE` is the body of an answer: `ERRORCODE` (0 is success), `ERRORCAUSE`, and
  whichever correlation field fits — `SERIAL`, `CMDNO`, `STREAMNAME`.
- `SESSION` is a string echoed back in the answer. The device sends its own; a server
  invents one for its own commands, and the format appears not to matter.
- Times are `yyyyMMddHHmmss` in the **device's local zone**, with no offset in the string,
  so the zone has to be known from outside. Telemetry carries epoch seconds separately.

Two anomalies break the obvious request-and-answer model:

1. **`CONFIGMODEL/GET` answers in `PARAMETER`, not in `RESPONSE`.** The real values arrive
   in the same fields the `"?"` placeholders were sent in.
2. **Telemetry arrives with no `MODULE` at all** — only a `TASKID`, with the fields at the
   root of the JSON. It is a separate branch of a decoder, not a variant of the envelope.

## Session lifecycle

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="img/session-dark.svg">
    <img alt="The session: CONNECT answered with ERRORCODE 0, the configuration asked for with question marks and answered in PARAMETER, keepalives, telemetry with only a TASKID, and a counting event when a door opens" src="img/session-light.svg">
  </picture>
</p>

```
device → server   CERTIFICATE / CONNECT      {"PARAMETER":{"DSNO":"00E4006A50"}}
server → device   CERTIFICATE / CONNECT      RESPONSE ERRORCODE 0, SESSION echoed
server → device   CONFIGMODEL / GET          channel configuration, with "?" placeholders
device → server   CONFIGMODEL / GET          the same shape with real values
device → server   CERTIFICATE / KEEPALIVE    periodically
device → server   {"TASKID": ...}            periodic hardware telemetry
device → server   DEVEMM / UPPSTATISTICS     a counting event, when a door opens
```

The server's answers are byte-exact, field order included:

```json
{"MODULE":"CERTIFICATE","OPERATION":"CONNECT","RESPONSE":{"ERRORCAUSE":"","ERRORCODE":0},"SESSION":"<session>"}
{"MODULE":"CERTIFICATE","OPERATION":"KEEPALIVE","RESPONSE":{"ERRORCAUSE":"","ERRORCODE":0},"SESSION":"<session>"}
{"TASKID":"<taskId>","STATUS":0}
{"MODULE":"DEVEMM","SESSION":"<session>","OPERATION":"UPPSTATISTICS","RESPONSE":{"ERRORCODE":0,"ERRORCAUSE":"","CMDNO":<cmdNo>}}
```

The configuration request a server sends after `CONNECT`, which is what the official
server was observed doing:

```json
{"MODULE":"CONFIGMODEL","OPERATION":"GET","PARAMETER":{"MDVR":{"TIMEP":"?","MAIN":"?","DOSD":"?"}},"SESSION":"<session>"}
```

What a server needs out of the answer is `MAIN[]`: each channel's number (`LCN`) and frame
rate (`FR`). `FR` matters more than it looks — the media channel carries no timestamps, so
presentation times have to be synthesized from a picture count and the frame rate. The
nesting is not fully pinned down: this library reads `MDVR.MAIN[]` and falls back to a
flat `MAIN[]`.

**There is no authentication.** `CONNECT` carries a serial number and nothing else, so
anyone who knows a `DSNO` can present themselves as that device. A `DSNO` is an
identifier, not a secret and not proof; access control belongs above this protocol, in an
allow-list and at the network layer.

## Device messages

### `DEVEMM / UPPSTATISTICS` — passenger counting

The only message with its own fix at the moment of the event, which is why counting is
sourced from here and not from the 808 channel.

| Field | Type | Meaning |
|---|---|---|
| `PARAMETER.CMDNO` | int | event number, echoed in the acknowledgement |
| `PARAMETER.UPP` | int | boarded during this event |
| `PARAMETER.DOWNP` | int | alighted during this event |
| `PARAMETER.DOORID` | int | door: 0 or 1 front, 2 and above rear |
| `PARAMETER.P.W` | string | latitude, e.g. `"6.26577"` |
| `PARAMETER.P.J` | string | longitude, e.g. `"-75.54688"` |
| `PARAMETER.P.T` | string | `yyyyMMddHHmmss`, device-local |

The single-letter keys inside `P` are what is on the wire. The coordinates are **strings**,
not numbers.

The field detail that is worth more than the decoding: **the device sends events it has
already delivered again after reconnecting**, which inflated totals by about 49% in
service. `CMDNO` restarts, so it cannot be the key. Deduplicate on a fingerprint of the
raw `PARAMETER` instead; `CountingEvent.Fingerprint` does that.

### Telemetry — a `TASKID` and no `MODULE`

| Field | Meaning |
|---|---|
| `TIME` | epoch seconds |
| `GPS.PLANNET` | satellites in view |
| `STORAGE[]` | `NO`, `FREESIZE`, `STATUS`, `SURPLUSTIME` (recording time left) |
| `CAMERA.CHN`, `CAMERA.STATUS` | raw channel and status values. The AD Plus 2.0 reports CHN 15 with four channels configured, so do not assume CHN is a count. |
| `RECORD[]` | `GROUP`, `STATUS` |
| `TEMP.*`, `VOLTAGE.*` | an open set of names; **the scale is unknown** |
| `FAULT.TYPE`, `FAULT.RECORDFAULT[]` | fault type and a record count; the code table is unknown |
| `DEVSTATUS[]` | `TYPE`, `ADDR`, `STATUS` |
| `COMMUNICATION[]` | `NO`, `EN`, `ICCID` |

**There is no position in telemetry**, only a satellite count. It is a health report.
Reports from an AD Plus 2.0 are partial: a block appears only when it changed, and a report
can carry nothing but `DEV` and one block.

### Answers to the server's commands

- `STORM / QUERYFILELIST` with a `RESPONSE`, correlated by `RESPONSE.SERIAL`, with the
  file count in `SENDFILECOUNT`.
- `MEDIASTREAMMODEL / REQUESTALIVEVIDEO`, `REQUESTREMOTEPLAYBACK` and
  `CONTROLREMOTEPLAYBACK` with a `RESPONSE`, where a non-zero `ERRORCODE` is a refusal.
  The decoder requires an explicit integer code. A missing or null code is not success.
  Success is not really confirmed by the answer: it is confirmed by the device opening the
  media connection.

### AD Plus 2.0

Captured from an AD Plus 2.0 (`DEVNAME` `ADPLUS2.0-STANDARD`, `PRO` `1.0.6`) on its
second server slot; the samples are under `testdata/adplus2`, with identifiers and
coordinates replaced.

- After `CONNECT` the device sends `DEVEMM / GETSUPPORTSERVICE` twice, once without
  `SESSION` and once with it, then `DEVEMM / DEVINFOCHANGEUPLOAD`.
- `DEVEMM / UPDATEIOSTATUS` (no `INFO`) carries `ACC.A`, the ignition, and a position `P`.
  A missing or null ignition reading is unknown, not off.
- `EVEM / SENDALARMINFO` is an alarm: `ALARMTYPE`, `ALARMNAME`, `SER`, an `EVTUUID` shared
  by its start (`CMDTYPE` 1) and end (`CMDTYPE` 0), `CMDNO`, `CURRENTTIME` and a position.
  No capture shows the server's answer, so `AckAlarm` is modelled on the counting one.
- A position `P` is `W` latitude and `J` longitude as strings, `T` the local clock, `S`
  speed in hundredths of km/h, `C` heading, `H` altitude and `V` 0 for a fix. A device
  without a fix sent `V` 1 and 0,0.
- Every 30 seconds a 40-byte binary frame with header bytes 1..2 `0x16 0x02` carries the
  position: longitude and latitude as big-endian uint32 millionths of a degree with the
  sign in bit 31, then heading and altitude matching `C` and `H` of the JSON position of
  the same moment, then the local time as 14 ASCII digits. Telemetry frames carry
  `0x1e 0x16` in those bytes, and every other JSON frame zeroes.
- The device also opens a second connection to the same port every 30 seconds and closes
  it without sending anything.

Unconfirmed: the units of `S`, `C` and `H` (heading looks like hundredths of a degree,
altitude like metres); the byte at offset 2 of the binary frame; whether `CURRENTTIME`
is UTC or the local clock written as epoch seconds; what an alarm expects in return.

### Unconfirmed

- `DEVEMM / DISPATHERPROXYMSG`, a remote-configuration tunnel the vendor's own cloud uses.
  Only the outer envelope is known: `PARAMETER.A` (direction), `DT` (type), `L` (length),
  `M` (multiplex id). The firmware's spelling of "dispatcher" is part of the protocol.

### Another model

A second Streamax recorder model sends two shapes the AD Plus 2.0 does not; the
samples are under `testdata/mdvr`, with identifiers replaced.

- `DEVEMM / UPDATEIOSTATUSINFO` is an input report. `PARAMETER.IO[]` carries `SNO`,
  `NAME`, `NSER`, `S` and `U`, beside `SERIAL`, `REAL` and `TIMESTAMP`. `TIMESTAMP` is
  UTC epoch seconds: in the capture it matched the frame's arrival within 1 s. `SNO`
  1..64 and the `NAME` and `NSER` length limits are this library's limits, not device
  facts. Unconfirmed: what the input `S` and `U`, `SERIAL` and `REAL` mean; `NAME` and
  `NSER` are read from the key name. The recorder did not resend a serial it had not had
  answered, so no answer is sent; unconfirmed whether one is expected.
- `DEVEMM / DEVINFOCHANGEUPLOAD` can carry a `WLM` block: `ICCID`, `IMEI`, `IMSI`,
  `IP`, `NN` (interface), `RSSI`, `NT` (network type), `NM` (network mode), `SIMS`,
  `EN`, `MN`, `MS` and `BHS`. Unconfirmed: what the numeric fields mean, and whether
  `NN` is the network interface, read from the key name. In one capture, the recorder
  reset its socket in the same second and the WLM carries an empty `IP`. Only `SIMS`
  has to be non-negative; the other numeric fields are kept raw as sent.

## Server commands

Every command goes in the same frame.

**Live video.** `CHANNEL` and `AUDIOVALID` are bitmasks, bit n−1 for channel n.
`STREAMTYPE` chooses the stream: `0` is the sub stream and `1` the main stream.

```json
{"MODULE":"MEDIASTREAMMODEL","OPERATION":"REQUESTALIVEVIDEO","PARAMETER":{"AUDIOVALID":1,"CHANNEL":1,"IPANDPORT":"host:21720","STREAMNAME":"1_00E4006A50_1_Ab3Xy9","STREAMTYPE":0},"SESSION":"<32 hex>"}
```

**Playback.** The same stream-name format with a `7_` prefix instead of `1_`:

```json
{"MODULE":"MEDIASTREAMMODEL","OPERATION":"REQUESTREMOTEPLAYBACK","PARAMETER":{"CHANNEL":1,"STARTTIME":"20260912093000","ENDTIME":"20260912093100","IPANDPORT":"host:21720","STREAMNAME":"7_00E4006A50_1_Ab3Xy9","STREAMTYPE":1,"VIDEOTYPE":2,"PBST":0},"SESSION":"<32 hex>"}
```

How `CHANNEL` is encoded for playback is **not pinned down**: an AD Plus 2.0 played camera 1
back with `CHANNEL:1`, which fits a plain number and the live bitmask alike, and one other
sample carried `CHANNEL:13`, which fits neither. This library sends the plain camera number.

**Stopping a playback session.** `PALYBACKCMD` is the firmware's own spelling. `CHANNEL`
is the same plain camera number; the device answers `ERRORCODE:40` `NO TASK` when playback has already
ended:

```json
{"MODULE":"MEDIASTREAMMODEL","OPERATION":"CONTROLREMOTEPLAYBACK","PARAMETER":{"CHANNEL":1,"PALYBACKCMD":0,"PT":4,"STREAMNAME":"7_..."},"SESSION":"<session>"}
```

There is no confirmed command for stopping live view at all. Closing the media connection
is what ends it.

**Which days have recordings:**

```json
{"MODULE":"STORM","OPERATION":"GETCALENDAR","SESSION":"<session>","PARAMETER":{"CALENDARTYPE":2,"SERIAL":123,"CHANNEL":2147483647,"TIMEZONEOFFSET":780,"STREAMTYPE":1,"FILETYPE":65535,"RFSTORAGE":0}}
```

`CHANNEL:2147483647` is a confirmed sentinel for every channel. The only combination that
returns real data is `RFSTORAGE:0` with `STREAMTYPE:1`; `RFSTORAGE:1` always answers
`ERRORCODE:6`, and `RFSTORAGE:0` with `STREAMTYPE:0` succeeds with a count of zero.
`TIMEZONEOFFSET` is the device clock's offset from UTC in minutes east, `180` for a
recorder set to UTC+3. Both `SERIAL` and `TIMEZONEOFFSET` are required: without them the
device answers `ERRORCODE:42`. The answer is `RESPONSE.CALENDER`, a list of
`yyyymmdd` + flags strings.

**The file list**, which is how the exact segment boundaries are found:

```json
{"MODULE":"STORM","OPERATION":"QUERYFILELIST","SESSION":"<session>","PARAMETER":{"SERIAL":8,"STARTTIME":"20261221000000","ENDTIME":"20261221235959","CHANNEL":31,"STREAMTYPE":1,"FILETYPE":65535,"RFSTORAGE":0}}
```

The answer is parallel arrays in `RESPONSE`: `RECORD` of `"start-end"` device-local
times, `RECORDCHANNEL` (0-based), `RECORDID`, `RECORDSIZE`, `FILETYPE`, `LOCK`, `AT`,
`STAMPID`, `STREAMTYPE`, beside `LASTRECORD`, `SENDFILECOUNT`, `SENDTIME` and `SERIAL`.

It is not optional. `REQUESTREMOTEPLAYBACK` works **only on the exact boundaries of a real
recording segment**; an arbitrary window around an event's time failed every time with
`ERRORCODE:26`. Fetching the clip for an event is therefore always two steps: query the
list, then ask for a segment it named.

## The media channel

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="img/media-dark.svg">
    <img alt="The media connection: the device dials the port, the first frame is a JSON handshake behind the same 12-byte header, then H.264 pictures either raw Annex-B or in framed type 0x0200 messages, and the presentation clock is synthesized from a picture count and the frame rate" src="img/media-light.svg">
  </picture>
</p>

A separate TCP connection that **the device opens**, to the address from `IPANDPORT`.

1. The first frame is the 12-byte header and JSON: `CERTIFICATE / CREATESTREAM` carrying
   `PARAMETER.STREAMNAME`. That name is the only thing tying the connection to a device
   and a channel, and the server knows it because the server issued it in the command.
2. The server answers:
   ```json
   {"MODULE":"CERTIFICATE","OPERATION":"CREATESTREAM","RESPONSE":{"ERRORCODE":0,"STREAMNAME":"..."},"SESSION":"..."}
   ```
3. Everything after that is Annex-B video, in one of two forms depending on the model.

**Raw Annex-B.** The earlier capture is a raw H.264 Annex-B elementary stream with
nothing around it. Confirmed against a 400 KB dump of a live session: plain `00 00 00 01`
start codes, SPS and PPS and an IDR first, then a PPS and a P-slice per picture. There is
no RTP and no SSRC — the `SSRC`, `CSRC` and `PT` fields on the control channel are session
bookkeeping, not packet headers.

**Framed media pictures.** A recorder sends a sequence of ordinary 12-byte N9M frames,
one per picture. Live media frames are `0x0200` plus the 0-based camera index in their low
byte (`0x0200` for camera 1, `0x0201` for camera 2, up to `0x021f`). Playback media frames
are `0x0400` plus the 0-based camera index in their low byte (`0x0400` for camera 1, up to
`0x041f`); the low-byte camera numbering is assumed by analogy with live, because playback
captures so far showed only the first camera. Byte 0 is `0x08`, bytes 1..2 the type, bytes
5..7 the payload length as a big-endian uint24, and byte 8 `0x52`. Confirmed from live
captures of both cameras and a 19 MB playback capture of 1121 frames all `0x0400`;
payloads over 65535 bytes occur on the main stream.

Each media payload starts with a 4-byte tag, then a 24-bit little-endian length:

```
offset      size  value
0           1     camera index, 0-based (0..31)
1..4        3     '2' 'd' 'c' key-frame picture, '3' 'd' 'c' any other picture,
                  '4' 'd' 'c' fixed-size non-picture frame (skipped)
4..7        3     N, uint24 LE: length of the Annex-B at the end of the payload
7..end-N    ...   device metadata (overlay boxes, a text block), skipped
end-N..end  N     the picture's Annex-B, starting 00 00 00 01; a key frame carries
                  the parameter sets and the key picture
```

"dc" is the AVI FourCC for compressed video. `N` may not exceed the payload length minus
7. Byte 7 and the rest of the sub-header vary between frames and are unknown. Key frames
arrive about every 15 pictures inside one connection, so the "one key frame per session"
observation holds for the earlier model only.

What that means for an implementation:

- Read boundaries have nothing to do with NAL, picture or frame boundaries, so a server
  needs its own splitter and frame reader. In raw mode the next start code or a clean
  end of stream completes the last unit. `n9m.MediaReader` peeks the first bytes
  and reads either form, returning `MediaPicture{Key, Channel, AnnexB}` per picture for
  both live (`0x0200`..`0x021f`) and playback (`0x0400`..`0x041f`) framed types,
  skipping non-picture media frames; `n9m/annexb` is the splitter and presentation
  clock behind its raw mode.
- **There are no presentation timestamps** in either form. They have to be synthesized
  from a count of pictures (NAL types 1 and 5) and the frame rate from `CONFIGMODEL`.
  Without that, a playback stream arriving faster than real time destroys the timeline.
- **No audio arrives**, although `AUDIOVALID` asks for it. A byte-level search of a real
  dump found 24 ADTS sync candidates in 180 KB and none of them chained to the next at the
  offset a real stream would have: they are coincidences inside compressed video.
- The volumes are real. Observed clips ran from 15 MB to 275 MB.

## Firmware behaviour to plan for

| Observation | What it forces |
|---|---|
| **One media task slot** per device | Any stream left open answers `ERRORCODE:26` "TASK FULL" to *every* later video request, until the DVR reboots. Tear the previous one down before asking again. |
| The slot is **not freed instantly** | Close, wait about a second, then ask. Otherwise it is TASK FULL again. |
| **One keyframe per media session** on the earlier model, live and playback alike | In that capture there is nothing to cut a second HLS segment on. The workaround there is to re-create the live session every few seconds, since each new one starts with fresh SPS, PPS and an IDR; the price is a short freeze per cycle. An AD Plus 2.0 sends a key frame about every 15 pictures inside one connection, so it does not need that workaround. |
| Playback **ignores `ENDTIME`** and runs far faster than real time | The server has to count. A clip bounded at 30 seconds by the clock arrived as 7809 pictures of real 1080p; the count is the duration times the frame rate. |
| Counting events are sent again after a reconnect | Deduplication is mandatory, on the raw event and not on `CMDNO`. |
| Non-JSON frames appear on the control channel | A decoder must neither crash nor treat them as an error. |

## Confirmed and unconfirmed

Confirmed by capture: the framing; `CONNECT` and `KEEPALIVE` and their answers; the
`TASKID` telemetry and its acknowledgement; `UPPSTATISTICS` with `P.W`, `P.J` and `P.T`
and the acknowledgement echoing `CMDNO`; `CONFIGMODEL/GET` answering in `PARAMETER`;
`REQUESTALIVEVIDEO` with a channel bitmask; `GETCALENDAR` with `RFSTORAGE:0` and
`STREAMTYPE:1`; `QUERYFILELIST` and correlation by `SERIAL`; playback needing exact
segment boundaries; `CREATESTREAM`; the absence of audio; one task slot. Confirmed on the
earlier model: raw Annex-B with no wrapper after the handshake; one keyframe per session.

Confirmed on an AD Plus 2.0: `UPDATEIOSTATUS` with `ACC.A` and `P`; `SENDALARMINFO`;
`GETSUPPORTSERVICE`; `DEVINFOCHANGEUPLOAD`; the binary position frame; partial telemetry;
type media pictures with a key picture about every 15 pictures.
Confirmed on another model: `UPDATEIOSTATUSINFO`; `DEVINFOCHANGEUPLOAD` with `WLM`.

Unconfirmed: the contents of the `DISPATHERPROXYMSG` tunnel; the fields marked
unconfirmed above; how `CHANNEL` is encoded for playback; the scale of
`TEMP` and `VOLTAGE`; the code tables for `FAULT.TYPE` and `ERRORCODE` beyond `0`, `6` and
`26`; the full `PARAMETER` set per model; whether a real stop command for live view
exists; the behaviour of `PBST`, `VIDEOTYPE`, `PT`, `CALENDARTYPE` and `FILETYPE` outside
the values above.

Those close with hardware, or with one more capture from someone who has it. If you have
either, [CONTRIBUTING.md](../.github/CONTRIBUTING.md) says what to send.
