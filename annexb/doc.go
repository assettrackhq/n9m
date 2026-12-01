// Package annexb splits the N9M media channel into H.264 NAL units.
//
// After the handshake, a media connection carries a raw Annex-B elementary stream:
// NAL units separated by start codes, with no RTP, no length prefixes and no
// timestamps of any kind. Everything a player needs beyond the bytes — when each
// picture should be shown — has to be reconstructed from the configured frame rate,
// which is what Clock is for.
package annexb
