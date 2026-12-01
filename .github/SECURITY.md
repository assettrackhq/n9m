# Security

## What counts

This library reads bytes that arrive over the public internet from devices nobody
controls. N9M has no authentication at all — `CONNECT` carries a serial number and nothing
else — and the media channel accepts anything that connects to it, so both are exposed
surfaces and the following are vulnerabilities rather than bugs:

- a panic on any input: index out of range, slice bounds, nil dereference
- an allocation or a loop that a short or malformed frame can drive unbounded, including a
  media stream that never produces a start code
- a read that escapes the frame it came with, or hands back another connection's bytes

What is not a vulnerability here: a `DSNO` being accepted as an identity. The protocol has
no way to prove one, this is documented in README.md and docs/PROTOCOL.md, and the access
control belongs in the application above the library.

The simulator under `cmd/` is a development tool, and is out of scope.

## Reporting

Use GitHub's private vulnerability reporting:
<https://github.com/assettrackhq/n9m/security/advisories/new>. The report stays private
until an advisory is published, and it stays attached to the code.

Send the frame. The bytes matter more than the description. Expect a first reply within a
few working days.

Please do not open a public issue for something that crashes a server.
