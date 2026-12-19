// Package annexb splits the N9M media channel into H.264 NAL units.
//
// On one model a media connection carries a raw Annex-B elementary stream after the
// handshake: NAL units separated by start codes, with no RTP, no length prefixes and
// no timestamps of any kind. An AD Plus 2.0 wraps each picture in a type 0x0200 N9M
// frame whose payload carries Annex-B at its end; n9m.MediaReader reads both forms.
// Everything a player needs beyond the bytes — when each picture should be shown —
// has to be reconstructed from the configured frame rate, which is what Clock is for.
package annexb
