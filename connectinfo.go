package n9m

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// The longest strings a CONNECT may carry for each field. DSNO has MaxDSNOLen of its
// own.
const (
	maxModelLen    = 64
	maxFirmwareLen = 32
	maxEVLen       = 32
	maxCompanyLen  = 64
	maxCNAMELen    = 64
	maxEIDLen      = 64
	maxPlateLen    = 32
	maxICCIDLen    = 32
)

// A ConnectInfo is the full PARAMETER of a CONNECT. The AD Plus 2.0 sends more than
// the serial number; Raw keeps every key, including the ones not given a field here.
type ConnectInfo struct {
	// DSNO is the serial number, validated by DSNO.
	DSNO string

	// Model is DEVNAME, e.g. "ADPLUS2.0-STANDARD".
	Model string

	// Channels is CHANNEL, the number of channels (4 in the capture).
	Channels int

	// Firmware is PRO. Unconfirmed: that PRO is the firmware version; the capture
	// carries "1.0.6".
	Firmware string

	// EV is EV as sent. Unconfirmed: what it names; the capture carries "V2.0".
	EV string

	// Company is CPN, e.g. "STREAMAX".
	Company string

	// CNAME is CNAME as sent. Unconfirmed: what it names; the capture carries
	// "CUSTOM_STREAMAX".
	CNAME string

	// EID is EID as sent. Unconfirmed: what it is an identifier of; the capture
	// carries "EXAMPLE".
	EID string

	// Plate is CARNUM. Unconfirmed: read from the key name; empty in every capture.
	Plate string

	// ICCID is the SIM's ICCID. Unconfirmed: read from the key name; empty in every
	// capture.
	ICCID string

	// NET is NET as sent. Unconfirmed: what the number means; the capture carries 2.
	NET int

	// DEVTYPE is DEVTYPE as sent. Unconfirmed: what the number means; the capture
	// carries 1.
	DEVTYPE int

	// DEVCLASS is DEVCLASS as sent. Unconfirmed: what the number means; the capture
	// carries 4.
	DEVCLASS int

	// MTYPE is MTYPE as sent. Unconfirmed: what the number means; the capture carries
	// 241.
	MTYPE int

	// STYPE is STYPE as sent. Unconfirmed: what the number means; the capture carries
	// 234.
	STYPE int

	// Raw is every PARAMETER key as it arrived, so a model that sends more fields
	// than this struct does not lose them.
	Raw map[string]json.RawMessage
}

// ConnectInfo decodes a CONNECT's PARAMETER. DSNO is required and validated by DSNO;
// the other fields may be absent. Non-empty strings have to be visible ASCII within
// the field's length limit, and the numeric fields may not be negative.
func (m *Message) ConnectInfo() (*ConnectInfo, error) {
	if m.Kind() != KindConnect {
		return nil, fmt.Errorf("n9m: %s is not a connect message", m.Kind())
	}
	dsno, err := m.DSNO()
	if err != nil {
		return nil, err
	}
	var p struct {
		Model    string `json:"DEVNAME"`
		Channels int    `json:"CHANNEL"`
		Firmware string `json:"PRO"`
		EV       string `json:"EV"`
		Company  string `json:"CPN"`
		CNAME    string `json:"CNAME"`
		EID      string `json:"EID"`
		Plate    string `json:"CARNUM"`
		ICCID    string `json:"ICCID"`
		NET      int    `json:"NET"`
		DEVTYPE  int    `json:"DEVTYPE"`
		DEVCLASS int    `json:"DEVCLASS"`
		MTYPE    int    `json:"MTYPE"`
		STYPE    int    `json:"STYPE"`
	}
	if err := json.Unmarshal(m.Parameter, &p); err != nil {
		return nil, fmt.Errorf("n9m: decode PARAMETER: %w", err)
	}
	for _, c := range []struct {
		name  string
		value string
		limit int
	}{
		{"DEVNAME", p.Model, maxModelLen},
		{"PRO", p.Firmware, maxFirmwareLen},
		{"EV", p.EV, maxEVLen},
		{"CPN", p.Company, maxCompanyLen},
		{"CNAME", p.CNAME, maxCNAMELen},
		{"EID", p.EID, maxEIDLen},
		{"CARNUM", p.Plate, maxPlateLen},
		{"ICCID", p.ICCID, maxICCIDLen},
	} {
		if c.value != "" && !printable(c.value, c.limit) {
			return nil, fmt.Errorf("n9m: %s is not 0..%d characters of visible ASCII (%d bytes)", c.name, c.limit, len(c.value))
		}
	}
	for _, c := range []struct {
		name  string
		value int
	}{
		{"CHANNEL", p.Channels},
		{"NET", p.NET},
		{"DEVTYPE", p.DEVTYPE},
		{"DEVCLASS", p.DEVCLASS},
		{"MTYPE", p.MTYPE},
		{"STYPE", p.STYPE},
	} {
		if c.value < 0 {
			return nil, fmt.Errorf("n9m: %s is negative: %d", c.name, c.value)
		}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(m.Parameter, &raw); err != nil {
		return nil, fmt.Errorf("n9m: decode PARAMETER: %w", err)
	}
	return &ConnectInfo{
		DSNO:     dsno,
		Model:    p.Model,
		Channels: p.Channels,
		Firmware: p.Firmware,
		EV:       p.EV,
		Company:  p.Company,
		CNAME:    p.CNAME,
		EID:      p.EID,
		Plate:    p.Plate,
		ICCID:    p.ICCID,
		NET:      p.NET,
		DEVTYPE:  p.DEVTYPE,
		DEVCLASS: p.DEVCLASS,
		MTYPE:    p.MTYPE,
		STYPE:    p.STYPE,
		Raw:      raw,
	}, nil
}

// nullParameter reports whether raw is absent or the JSON literal null.
func nullParameter(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) == 0 || string(raw) == "null"
}

// SupportService decodes DEVEMM/GETSUPPORTSERVICE: the services the device says it
// supports, each mapped to its value as sent. A missing or null PARAMETER is an
// error. The service names and values are passed through; a negative value is an
// error.
func (m *Message) SupportService() (map[string]int, error) {
	if m.Kind() != KindSupportService {
		return nil, fmt.Errorf("n9m: %s is not a support service message", m.Kind())
	}
	if nullParameter(m.Parameter) {
		return nil, errors.New("n9m: support service has no PARAMETER")
	}
	var services map[string]int
	if err := json.Unmarshal(m.Parameter, &services); err != nil {
		return nil, fmt.Errorf("n9m: decode support service: %w", err)
	}
	for name, value := range services {
		if value < 0 {
			return nil, fmt.Errorf("n9m: support service %s is negative: %d", name, value)
		}
	}
	return services, nil
}

// DevInfoChange decodes DEVEMM/DEVINFOCHANGEUPLOAD as raw PARAMETER values keyed by
// name. A missing or null PARAMETER is an error. The capture carries only CVSI, and
// what its nested fields mean is unconfirmed, so nothing is interpreted.
func (m *Message) DevInfoChange() (map[string]json.RawMessage, error) {
	if m.Kind() != KindDevInfoChange {
		return nil, fmt.Errorf("n9m: %s is not a device info change", m.Kind())
	}
	if nullParameter(m.Parameter) {
		return nil, errors.New("n9m: device info change has no PARAMETER")
	}
	var change map[string]json.RawMessage
	if err := json.Unmarshal(m.Parameter, &change); err != nil {
		return nil, fmt.Errorf("n9m: decode device info change: %w", err)
	}
	return change, nil
}
