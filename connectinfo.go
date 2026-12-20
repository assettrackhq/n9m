package n9m

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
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

	// Plate is CARNUM. Unlike the other string fields it may carry spaces and
	// printable UTF-8, such as "WA 1234" or a Chinese plate. Unconfirmed: read from
	// the key name; empty in every capture.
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
// the field's length limit, except CARNUM, which allows spaces and printable UTF-8;
// the numeric fields may not be negative.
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
		{"ICCID", p.ICCID, maxICCIDLen},
	} {
		if c.value != "" && !printable(c.value, c.limit) {
			return nil, fmt.Errorf("n9m: %s is not 0..%d characters of visible ASCII (%d bytes)", c.name, c.limit, len(c.value))
		}
	}
	if p.Plate != "" && !displayText(p.Plate, maxPlateLen) {
		return nil, fmt.Errorf("n9m: CARNUM is not printable UTF-8 within %d bytes (%d bytes)", maxPlateLen, len(p.Plate))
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

// A Modem is the WLM block of DEVEMM/DEVINFOCHANGEUPLOAD: the recorder's wireless
// modem state. Another Streamax model sends it in the same operation where the
// AD Plus 2.0 carries only CVSI. Unconfirmed: what the numeric fields mean and their
// units; they are kept raw as sent.
type Modem struct {
	// ICCID is the SIM's ICCID. Empty when the report carries none.
	ICCID string

	// IMEI is the modem's IMEI. Empty when the report carries none.
	IMEI string

	// IMSI is the SIM's IMSI. Empty when the report carries none.
	IMSI string

	// IP is the modem's address as text. Empty when the report carries none.
	IP string

	// Interface is NN. Unconfirmed: read from the key name; the capture carries
	// "ppp0".
	Interface string

	// RSSI is RSSI as sent. Unconfirmed: the scale or units.
	RSSI int

	// NetType is NT as sent. Unconfirmed: the network type numbering.
	NetType int

	// NetMode is NM as sent. Unconfirmed: what the number means; the capture
	// carries 7.
	NetMode int

	// SIMs is SIMS as sent. Unconfirmed: whether it counts SIM slots or the active
	// SIM.
	SIMs int

	// En is EN as sent. Unconfirmed: what the number means; both captures carry 0.
	En int

	// Enabled is En != 0. Unconfirmed: the meaning; both captures carry 0.
	Enabled bool

	// MN is MN as sent. Unconfirmed: what it means; the capture carries 25.
	MN int

	// MS is MS as sent. Unconfirmed: what it means; the capture carries 0.
	MS int

	// BHS is BHS as sent. Unconfirmed: what it means; the captures carry 2 and 6.
	BHS int

	// Raw is every WLM key as it arrived, so a model that sends more fields than
	// this struct does not lose them.
	Raw map[string]json.RawMessage
}

// Online reports whether the modem reported an IP address: IP != "". A nil receiver
// reports false. In one capture, the recorder reset its socket in the same second
// and the WLM carries an empty IP, so an empty IP is what the device reported on the
// way down, not proof the modem is off. Unconfirmed: what it reports while the modem
// has no address.
func (m *Modem) Online() bool { return m != nil && m.IP != "" }

// Modem decodes DEVEMM/DEVINFOCHANGEUPLOAD's WLM block. A missing or null PARAMETER
// is an error, like DevInfoChange. It returns nil, nil when PARAMETER is an object
// without WLM, as on the AD Plus 2.0's CVSI-only report.
//
// Non-empty strings have to be visible ASCII within the library's limits (ICCID,
// IMEI, IMSI and NN), a non-empty IP has to parse as an IPv4 or IPv6 address, and
// SIMS may not be negative. The other numeric fields are kept raw as sent, whatever
// their sign. Enabled is En != 0.
func (m *Message) Modem() (*Modem, error) {
	if m.Kind() != KindDevInfoChange {
		return nil, fmt.Errorf("n9m: %s is not a device info change", m.Kind())
	}
	if nullParameter(m.Parameter) {
		return nil, errors.New("n9m: device info change has no PARAMETER")
	}
	var p struct {
		WLM *json.RawMessage `json:"WLM"`
	}
	if err := json.Unmarshal(m.Parameter, &p); err != nil {
		return nil, fmt.Errorf("n9m: decode device info change: %w", err)
	}
	if p.WLM == nil || nullParameter(*p.WLM) {
		return nil, nil
	}
	var w struct {
		ICCID     string `json:"ICCID"`
		IMEI      string `json:"IMEI"`
		IMSI      string `json:"IMSI"`
		IP        string `json:"IP"`
		Interface string `json:"NN"`
		RSSI      int    `json:"RSSI"`
		NetType   int    `json:"NT"`
		NetMode   int    `json:"NM"`
		SIMs      int    `json:"SIMS"`
		En        int    `json:"EN"`
		MN        int    `json:"MN"`
		MS        int    `json:"MS"`
		BHS       int    `json:"BHS"`
	}
	if err := json.Unmarshal(*p.WLM, &w); err != nil {
		return nil, fmt.Errorf("n9m: decode device info change WLM: %w", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(*p.WLM, &raw); err != nil {
		return nil, fmt.Errorf("n9m: decode device info change WLM: %w", err)
	}
	for _, c := range []struct {
		name  string
		value string
		limit int
	}{
		{"ICCID", w.ICCID, maxICCIDLen},
		{"IMEI", w.IMEI, maxIMEILen},
		{"IMSI", w.IMSI, maxIMSILen},
		{"IP", w.IP, maxIPAddrLen},
		{"NN", w.Interface, maxAddrLen},
	} {
		if c.value != "" && !printable(c.value, c.limit) {
			return nil, fmt.Errorf("n9m: device info change WLM %s is not 0..%d characters of visible ASCII (%d bytes)", c.name, c.limit, len(c.value))
		}
	}
	if w.IP != "" {
		if _, err := netip.ParseAddr(w.IP); err != nil {
			return nil, fmt.Errorf("n9m: device info change WLM IP %q is not an IP address", w.IP)
		}
	}
	if w.SIMs < 0 {
		return nil, fmt.Errorf("n9m: device info change WLM SIMS is negative: %d", w.SIMs)
	}
	return &Modem{
		ICCID:     w.ICCID,
		IMEI:      w.IMEI,
		IMSI:      w.IMSI,
		IP:        w.IP,
		Interface: w.Interface,
		RSSI:      w.RSSI,
		NetType:   w.NetType,
		NetMode:   w.NetMode,
		SIMs:      w.SIMs,
		En:        w.En,
		Enabled:   w.En != 0,
		MN:        w.MN,
		MS:        w.MS,
		BHS:       w.BHS,
		Raw:       raw,
	}, nil
}
