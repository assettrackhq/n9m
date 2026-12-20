package n9m

import (
	"encoding/json"
	"fmt"
)

// A Channel is one camera input as the device has it configured.
type Channel struct {
	// Number is LCN, the logical channel number the video commands take.
	Number int

	// FPS is FR, the configured frame rate. The media channel carries no timestamps,
	// so this is the only thing a server can build a presentation clock out of.
	FPS float64
}

// ChannelConfig decodes the answer to GetChannelConfig.
//
// The device answers inside PARAMETER, in the same place the "?" placeholders were
// sent, and not inside RESPONSE like every other command. The channel array is at
// MDVR.MAIN on some firmware and at MAIN on others, so both are read. An echo of the
// request, where MAIN is still the string "?", decodes to no channels and no error.
func (m *Message) ChannelConfig() ([]Channel, error) {
	if m.Module != ModuleConfig || m.Operation != OpGet {
		return nil, fmt.Errorf("n9m: %s/%s is not a configuration answer", m.Module, m.Operation)
	}
	var p struct {
		MDVR struct {
			Main json.RawMessage `json:"MAIN"`
		} `json:"MDVR"`
		Main json.RawMessage `json:"MAIN"`
	}
	if err := json.Unmarshal(m.Parameter, &p); err != nil {
		return nil, fmt.Errorf("n9m: decode configuration: %w", err)
	}
	main := p.MDVR.Main
	if len(main) == 0 || main[0] != '[' {
		main = p.Main
	}
	if len(main) == 0 || main[0] != '[' {
		return nil, nil
	}
	var entries []struct {
		LCN int     `json:"LCN"`
		FR  float64 `json:"FR"`
	}
	if err := json.Unmarshal(main, &entries); err != nil {
		return nil, fmt.Errorf("n9m: decode MAIN: %w", err)
	}
	channels := make([]Channel, 0, len(entries))
	for _, e := range entries {
		channels = append(channels, Channel{Number: e.LCN, FPS: e.FR})
	}
	return channels, nil
}
