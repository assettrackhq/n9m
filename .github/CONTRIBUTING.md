# Contributing

This protocol is undocumented by its vendor, and this library was written from someone
else's captures rather than from hardware we own. So the most useful thing you can send is
bytes.

## What helps most

- **A frame the library gets wrong.** The whole frame as hex, or the JSON if the framing
  was fine, plus the device model and firmware and what you expected. One frame is enough
  to write a test from.
- **A capture that settles something unconfirmed.** docs/PROTOCOL.md ends with the list:
  ignition, continuous GPS over N9M, how `CHANNEL` is encoded for playback, the scale of
  `TEMP` and `VOLTAGE`, the `FAULT.TYPE` and `ERRORCODE` tables, whether live view has a
  real stop command. Any of those closes with one capture from someone who has a device.
- **A message that is not in the catalogue.** Same thing: the JSON, and what the device
  was doing at the time.
- **Firmware that behaves differently.** The habits in docs/PROTOCOL.md section on firmware
  behaviour are what one fleet did. If yours differs, that is worth knowing, and
  `cmd/fake-mdvr` is where it goes so it can be tested against.

A request with no bytes in it is hard to act on, and will wait.

## Rules of the house

- **The library has no dependencies and never will.** `go.sum` must not appear; CI fails
  if it does. The standard library's `encoding/json` covers this protocol.
- **Confirmed and unconfirmed stay marked.** If a change relies on a guess, say so in the
  doc comment and in docs/PROTOCOL.md. Smoothing over the difference is the one thing that
  would make this repository worse than no repository.
- **The decoder does not crash.** It reads bytes from whatever can open a socket. A fix
  that touches the framing, the envelope or the splitter should run the fuzz targets.
- **A fix comes with a test that fails without it.** A new message shape comes with a
  sample under `testdata/`, which is also what the catalogue test reads.

## Before opening a pull request

```bash
gofmt -l .
go vet ./...
go test ./...
go build ./cmd/...
```

CI runs the same commands.

## Licence

Apache-2.0, and there is no CLA: opening a pull request contributes the change under the
licence of the project, as section 5 of Apache-2.0 says.

## What to expect

This is maintained alongside a product rather than as a project of its own. Issues with
bytes in them get read first; the rest may sit for a while.
