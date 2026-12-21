// Package annexb splits the N9M media channel into Annex-B NAL units.
//
// On one model a media connection carries a raw Annex-B elementary stream after the
// handshake: NAL units separated by start codes, with no RTP, no length prefixes and
// no timestamps of any kind. Framed media carries each picture's Annex-B at the end
// of a 12-byte N9M frame; n9m.MediaReader reads both forms. Everything a player needs
// beyond the bytes — when each picture should be shown — has to be reconstructed
// from the configured frame rate, which is what Clock is for.
package annexb
