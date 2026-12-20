package n9m

import (
	"encoding/json"
	"fmt"
	"math"
	"time"
)

// Telemetry is the periodic device report: disks, cameras, recording state, power and
// faults. Reports are partial: a block appears only when it changed, so a pointer field
// that is nil means the device did not report that block in this message, not that it
// is zero. It is not a position report: a telemetry report carries no coordinates, only
// a satellite count. On the original devices positions arrive over JT/T 808 on the
// device's second server slot, but an AD Plus 2.0 also sends them over N9M itself, in
// UPDATEIOSTATUS, SENDALARMINFO and a binary frame.
//
// The report carries no MODULE and its fields sit at the root of the JSON.
type Telemetry struct {
	// TaskID has to go back in the acknowledgement.
	TaskID string

	// Time is the device clock as epoch seconds, so this one is unambiguous. It is zero
	// when the report carries no TIME and otherwise falls in MinYear..MaxYear.
	Time time.Time

	// Satellites is the same value as GPS.Plannet, kept for compatibility.
	Satellites int

	// Dev is DEV, the recorder's own identity. Nil when the report does not carry it.
	Dev *DevInfo

	// GPS is GPS, the receiver's state. Nil when the report does not carry it.
	GPS *GPS

	// PowerInfo is POWERINFO, ignition and power state. Nil when the report does not
	// carry it.
	PowerInfo *PowerInfo

	// HDD is HDD, the disk slots. Nil when the report does not carry it.
	HDD []HDDSlot

	// WiFi is WIFI, the wireless interfaces. Nil when the report does not carry it.
	WiFi []WiFi

	// TimeCalib is TIMECALIB, the clock correction the device applied. Nil when the
	// report does not carry it.
	TimeCalib *TimeCalib

	Storage []StorageSlot

	// HasCamera reports whether the report carried a CAMERA object, including one whose
	// fields are all zero. Camera is zero when HasCamera is false.
	HasCamera bool
	Camera    Camera

	Records       []RecordGroup
	DevStatus     []DevStatus
	Communication []SIM

	// Temp and Voltage are reported as named numbers. Unconfirmed: the scale. Values
	// are carried through as they arrived, undivided; RTC 3700 looks like hundredths
	// of a degree Celsius, and MAIN 1240 beside a 12 V vehicle looks like hundredths
	// of a volt.
	Temp    map[string]float64
	Voltage map[string]float64

	// Fault is present only when the device reports one. Unconfirmed: what the type
	// numbers mean.
	Fault *Fault
}

// A DevInfo is the DEV block: the recorder identifying itself.
type DevInfo struct {
	// Addr is ADDR. It was empty in every capture.
	Addr string

	// Chip is CHIP, the serial number; it is the same value CONNECT carries as DSNO.
	Chip string

	// Model is DEVMODEL.
	Model string

	// Type is DEVTYPE. Unconfirmed: the type numbering.
	Type int
}

// A GPS is the GPS block: the receiver's state. Unconfirmed: what the ANTENNA,
// SOURCE and STATUS numbers mean.
type GPS struct {
	// Antenna is ANTENNA as sent.
	Antenna int

	// Plannet is PLANNET, the satellites in view. Telemetry.Satellites carries the
	// same value, kept for compatibility.
	Plannet int

	// Source is SOURCE as sent.
	Source int

	// Status is STATUS as sent; the captures carry 0 and 1.
	Status int
}

// A PowerInfo is the POWERINFO block: ignition and power state.
type PowerInfo struct {
	// AccStatus is ACCSTATUS, the ignition. The captures carry 0 and 1.
	AccStatus int

	// AccStatusTime is ACCSTATUSTIME, epoch seconds. It is zero when absent and
	// otherwise falls in MinYear..MaxYear.
	AccStatusTime time.Time

	// PowerOffReason is POWEROFFREASON as sent. Unconfirmed: what the numbers mean and
	// whether zero is a reason or only absence.
	PowerOffReason int

	// PowerOnTime is POWERONTIME, epoch seconds. It is zero when absent and otherwise
	// falls in MinYear..MaxYear.
	PowerOnTime time.Time
}

// An HDDSlot is one entry of HDD.
type HDDSlot struct {
	// HFE is HFE as sent. Unconfirmed: what it means; every slot in the captures
	// carries 1.
	HFE int

	// No is NO, the slot number.
	No int

	// Status is STATUS as sent. Unconfirmed: the status numbering.
	Status int
}

// A WiFi is one entry of WIFI.
type WiFi struct {
	// En is EN as sent, kept raw because 0, 1 and 2 all appear. Unconfirmed: what 2
	// means.
	En int

	// Status is STATUS as sent. Unconfirmed: the meaning; 8 and 0 were observed.
	Status int

	// Strength is STRENGTH as sent. Unconfirmed: the scale; 0, 4 and 5 were observed.
	Strength int
}

// A TimeCalib is TIMECALIB, the clock correction the device applied: the clock before
// and after, as epoch seconds.
type TimeCalib struct {
	// BeforeTime is BEFORETIME. It is zero when absent and otherwise falls in
	// MinYear..MaxYear.
	BeforeTime time.Time

	// AfterTime is AFTERTIME. It is zero when absent and otherwise falls in
	// MinYear..MaxYear.
	AfterTime time.Time
}

// A StorageSlot is one disk or card.
type StorageSlot struct {
	No          int
	FreeSize    int64
	Status      int
	SurplusTime int

	// Health is HEALTH as sent. Unconfirmed: the numbering.
	Health int

	// PortAddr is PORTADDR as sent. Unconfirmed: the numbering.
	PortAddr int

	// TotalSize is TOTALSIZE as sent; beside FREESIZE it looks like bytes.
	TotalSize int64

	// Type is TYPE as sent. Unconfirmed: the numbering.
	Type int

	// User is USER as sent. Unconfirmed: the numbering.
	User int
}

// Camera is how many channels the device has and their combined state.
type Camera struct {
	// Channels is CHN as sent, raw. Unconfirmed: whether it is a channel count or a
	// mask; an AD Plus 2.0 reports CHN 15 while CONNECT reports CHANNEL 4.
	Channels int
	Status   int

	// VS is VS as sent. Unconfirmed: what it means; every capture carries 0.
	VS int
}

// A RecordGroup is the recording state of one group of channels.
type RecordGroup struct {
	Group  int
	Status int

	// Stream is STREAM as sent; 0 and 1 both appear for the same group.
	Stream int
}

// A DevStatus is the state of one attached device, addressed by type and address.
// Unconfirmed: the type numbering.
type DevStatus struct {
	Type   int
	Addr   int
	Status int
}

// A SIM is one modem slot.
type SIM struct {
	No int

	// En is EN as sent. Enabled is En != 0; En keeps the raw value.
	En      int
	Enabled bool
	ICCID   string
	IMEI    string
	IMSI    string

	// IPV4Addr and IPV6Addr are IPV4ADDR and IPV6ADDR as sent.
	IPV4Addr string
	IPV6Addr string

	// MS, NetMode, NetType and Strength are as sent. Unconfirmed: the units and the
	// code tables; STRENGTH was seen as 0 and 4.
	MS       int
	NetMode  int
	NetType  int
	Strength int
}

// A Fault is a reported malfunction. Unconfirmed: the type numbering.
type Fault struct {
	Type         int
	RecordFaults []int
}

// Limits on telemetry strings that have no matching limit in CONNECT.
const (
	maxAddrLen   = 64
	maxIMEILen   = 32
	maxIMSILen   = 32
	maxIPAddrLen = 64
)

// nonNegative rejects a negative value in a telemetry field.
func nonNegative(name string, n int64) error {
	if n < 0 {
		return fmt.Errorf("n9m: telemetry %s is negative: %d", name, n)
	}
	return nil
}

// checkTelemetryString rejects a non-empty string that is not visible ASCII within
// limit bytes.
func checkTelemetryString(name, value string, limit int) error {
	if value != "" && !printable(value, limit) {
		return fmt.Errorf("n9m: telemetry %s is not 0..%d characters of visible ASCII (%d bytes)", name, limit, len(value))
	}
	return nil
}

// parseEpoch reads an epoch-second telemetry time and rejects anything outside
// MinYear..MaxYear, like TIME.
func parseEpoch(name string, n int64) (time.Time, error) {
	first := time.Date(MinYear, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	past := time.Date(MaxYear+1, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	if n < first || n >= past {
		return time.Time{}, fmt.Errorf("n9m: telemetry %s %d outside the years %d..%d", name, n, MinYear, MaxYear)
	}
	return time.Unix(n, 0).UTC(), nil
}

// Telemetry decodes a telemetry report.
func (m *Message) Telemetry() (*Telemetry, error) {
	if m.Kind() != KindTelemetry {
		return nil, fmt.Errorf("n9m: %s is not a telemetry report", m.Kind())
	}
	var r struct {
		TaskID string `json:"TASKID"`
		Time   *int64 `json:"TIME"`
		Dev    *struct {
			Addr  string `json:"ADDR"`
			Chip  string `json:"CHIP"`
			Model string `json:"DEVMODEL"`
			Type  int    `json:"DEVTYPE"`
		} `json:"DEV"`
		GPS *struct {
			Antenna int `json:"ANTENNA"`
			Plannet int `json:"PLANNET"`
			Source  int `json:"SOURCE"`
			Status  int `json:"STATUS"`
		} `json:"GPS"`
		PowerInfo *struct {
			AccStatus      int    `json:"ACCSTATUS"`
			AccStatusTime  *int64 `json:"ACCSTATUSTIME"`
			PowerOffReason int    `json:"POWEROFFREASON"`
			PowerOnTime    *int64 `json:"POWERONTIME"`
		} `json:"POWERINFO"`
		HDD []struct {
			HFE    int `json:"HFE"`
			No     int `json:"NO"`
			Status int `json:"STATUS"`
		} `json:"HDD"`
		WiFi []struct {
			En       int `json:"EN"`
			Status   int `json:"STATUS"`
			Strength int `json:"STRENGTH"`
		} `json:"WIFI"`
		TimeCalib *struct {
			BeforeTime *int64 `json:"BEFORETIME"`
			AfterTime  *int64 `json:"AFTERTIME"`
		} `json:"TIMECALIB"`
		Storage []struct {
			No          int   `json:"NO"`
			FreeSize    int64 `json:"FREESIZE"`
			Status      int   `json:"STATUS"`
			SurplusTime int   `json:"SURPLUSTIME"`
			Health      int   `json:"HEALTH"`
			PortAddr    int   `json:"PORTADDR"`
			TotalSize   int64 `json:"TOTALSIZE"`
			Type        int   `json:"TYPE"`
			User        int   `json:"USER"`
		} `json:"STORAGE"`
		Camera *struct {
			Chn    int `json:"CHN"`
			Status int `json:"STATUS"`
			VS     int `json:"VS"`
		} `json:"CAMERA"`
		Record []struct {
			Group  int `json:"GROUP"`
			Status int `json:"STATUS"`
			Stream int `json:"STREAM"`
		} `json:"RECORD"`
		Temp    map[string]float64 `json:"TEMP"`
		Voltage map[string]float64 `json:"VOLTAGE"`
		Fault   *struct {
			Type         int   `json:"TYPE"`
			RecordFaults []int `json:"RECORDFAULT"`
		} `json:"FAULT"`
		DevStatus []struct {
			Type   int `json:"TYPE"`
			Addr   int `json:"ADDR"`
			Status int `json:"STATUS"`
		} `json:"DEVSTATUS"`
		Communication []struct {
			No       int    `json:"NO"`
			En       int    `json:"EN"`
			ICCID    string `json:"ICCID"`
			IMEI     string `json:"IMEI"`
			IMSI     string `json:"IMSI"`
			IPV4Addr string `json:"IPV4ADDR"`
			IPV6Addr string `json:"IPV6ADDR"`
			MS       int    `json:"MS"`
			NetMode  int    `json:"NETMODE"`
			NetType  int    `json:"NETTYPE"`
			Strength int    `json:"STRENGTH"`
		} `json:"COMMUNICATION"`
	}
	if err := json.Unmarshal(m.raw, &r); err != nil {
		return nil, fmt.Errorf("n9m: decode telemetry: %w", err)
	}

	t := &Telemetry{
		TaskID:  r.TaskID,
		Temp:    r.Temp,
		Voltage: r.Voltage,
	}
	if r.Camera != nil {
		t.HasCamera = true
		t.Camera = Camera{Channels: r.Camera.Chn, Status: r.Camera.Status, VS: r.Camera.VS}
	}
	if r.Time != nil {
		var err error
		if t.Time, err = parseEpoch("TIME", *r.Time); err != nil {
			return nil, err
		}
	}
	for _, c := range []struct {
		name string
		n    int64
	}{
		{"CAMERA.CHN", int64(t.Camera.Channels)},
		{"CAMERA.STATUS", int64(t.Camera.Status)},
		{"CAMERA.VS", int64(t.Camera.VS)},
	} {
		if err := nonNegative(c.name, c.n); err != nil {
			return nil, err
		}
	}
	if r.Dev != nil {
		if err := nonNegative("DEV.DEVTYPE", int64(r.Dev.Type)); err != nil {
			return nil, err
		}
		for _, c := range []struct {
			name  string
			value string
			limit int
		}{
			{"DEV.ADDR", r.Dev.Addr, maxAddrLen},
			{"DEV.CHIP", r.Dev.Chip, MaxDSNOLen},
			{"DEV.DEVMODEL", r.Dev.Model, maxModelLen},
		} {
			if err := checkTelemetryString(c.name, c.value, c.limit); err != nil {
				return nil, err
			}
		}
		t.Dev = &DevInfo{Addr: r.Dev.Addr, Chip: r.Dev.Chip, Model: r.Dev.Model, Type: r.Dev.Type}
	}
	if r.GPS != nil {
		for _, c := range []struct {
			name string
			n    int64
		}{
			{"GPS.ANTENNA", int64(r.GPS.Antenna)},
			{"GPS.PLANNET", int64(r.GPS.Plannet)},
			{"GPS.SOURCE", int64(r.GPS.Source)},
			{"GPS.STATUS", int64(r.GPS.Status)},
		} {
			if err := nonNegative(c.name, c.n); err != nil {
				return nil, err
			}
		}
		t.Satellites = r.GPS.Plannet
		t.GPS = &GPS{Antenna: r.GPS.Antenna, Plannet: r.GPS.Plannet, Source: r.GPS.Source, Status: r.GPS.Status}
	}
	if r.PowerInfo != nil {
		p := &PowerInfo{
			AccStatus:      r.PowerInfo.AccStatus,
			PowerOffReason: r.PowerInfo.PowerOffReason,
		}
		for _, c := range []struct {
			name string
			n    int64
		}{
			{"POWERINFO.ACCSTATUS", int64(p.AccStatus)},
			{"POWERINFO.POWEROFFREASON", int64(p.PowerOffReason)},
		} {
			if err := nonNegative(c.name, c.n); err != nil {
				return nil, err
			}
		}
		var err error
		if r.PowerInfo.AccStatusTime != nil {
			if p.AccStatusTime, err = parseEpoch("ACCSTATUSTIME", *r.PowerInfo.AccStatusTime); err != nil {
				return nil, err
			}
		}
		if r.PowerInfo.PowerOnTime != nil {
			if p.PowerOnTime, err = parseEpoch("POWERONTIME", *r.PowerInfo.PowerOnTime); err != nil {
				return nil, err
			}
		}
		t.PowerInfo = p
	}
	if r.HDD != nil {
		t.HDD = make([]HDDSlot, 0, len(r.HDD))
	}
	for _, h := range r.HDD {
		for _, c := range []struct {
			name string
			n    int64
		}{
			{"HDD.HFE", int64(h.HFE)},
			{"HDD.NO", int64(h.No)},
			{"HDD.STATUS", int64(h.Status)},
		} {
			if err := nonNegative(c.name, c.n); err != nil {
				return nil, err
			}
		}
		t.HDD = append(t.HDD, HDDSlot{HFE: h.HFE, No: h.No, Status: h.Status})
	}
	if r.WiFi != nil {
		t.WiFi = make([]WiFi, 0, len(r.WiFi))
	}
	for _, w := range r.WiFi {
		for _, c := range []struct {
			name string
			n    int64
		}{
			{"WIFI.EN", int64(w.En)},
			{"WIFI.STATUS", int64(w.Status)},
			{"WIFI.STRENGTH", int64(w.Strength)},
		} {
			if err := nonNegative(c.name, c.n); err != nil {
				return nil, err
			}
		}
		t.WiFi = append(t.WiFi, WiFi{En: w.En, Status: w.Status, Strength: w.Strength})
	}
	if r.TimeCalib != nil {
		c := new(TimeCalib)
		var err error
		if r.TimeCalib.BeforeTime != nil {
			if c.BeforeTime, err = parseEpoch("BEFORETIME", *r.TimeCalib.BeforeTime); err != nil {
				return nil, err
			}
		}
		if r.TimeCalib.AfterTime != nil {
			if c.AfterTime, err = parseEpoch("AFTERTIME", *r.TimeCalib.AfterTime); err != nil {
				return nil, err
			}
		}
		t.TimeCalib = c
	}
	if r.Storage != nil {
		t.Storage = make([]StorageSlot, 0, len(r.Storage))
	}
	for _, s := range r.Storage {
		for _, c := range []struct {
			name string
			n    int64
		}{
			{"STORAGE.NO", int64(s.No)},
			{"STORAGE.FREESIZE", s.FreeSize},
			{"STORAGE.STATUS", int64(s.Status)},
			{"STORAGE.SURPLUSTIME", int64(s.SurplusTime)},
			{"STORAGE.HEALTH", int64(s.Health)},
			{"STORAGE.PORTADDR", int64(s.PortAddr)},
			{"STORAGE.TOTALSIZE", s.TotalSize},
			{"STORAGE.TYPE", int64(s.Type)},
			{"STORAGE.USER", int64(s.User)},
		} {
			if err := nonNegative(c.name, c.n); err != nil {
				return nil, err
			}
		}
		t.Storage = append(t.Storage, StorageSlot{
			No:          s.No,
			FreeSize:    s.FreeSize,
			Status:      s.Status,
			SurplusTime: s.SurplusTime,
			Health:      s.Health,
			PortAddr:    s.PortAddr,
			TotalSize:   s.TotalSize,
			Type:        s.Type,
			User:        s.User,
		})
	}
	if r.Record != nil {
		t.Records = make([]RecordGroup, 0, len(r.Record))
	}
	for _, g := range r.Record {
		for _, c := range []struct {
			name string
			n    int64
		}{
			{"RECORD.GROUP", int64(g.Group)},
			{"RECORD.STATUS", int64(g.Status)},
			{"RECORD.STREAM", int64(g.Stream)},
		} {
			if err := nonNegative(c.name, c.n); err != nil {
				return nil, err
			}
		}
		t.Records = append(t.Records, RecordGroup{Group: g.Group, Status: g.Status, Stream: g.Stream})
	}
	if r.DevStatus != nil {
		t.DevStatus = make([]DevStatus, 0, len(r.DevStatus))
	}
	for _, d := range r.DevStatus {
		for _, c := range []struct {
			name string
			n    int64
		}{
			{"DEVSTATUS.TYPE", int64(d.Type)},
			{"DEVSTATUS.ADDR", int64(d.Addr)},
			{"DEVSTATUS.STATUS", int64(d.Status)},
		} {
			if err := nonNegative(c.name, c.n); err != nil {
				return nil, err
			}
		}
		t.DevStatus = append(t.DevStatus, DevStatus(d))
	}
	if r.Communication != nil {
		t.Communication = make([]SIM, 0, len(r.Communication))
	}
	for _, c := range r.Communication {
		for _, n := range []struct {
			name string
			n    int64
		}{
			{"COMMUNICATION.NO", int64(c.No)},
			{"COMMUNICATION.EN", int64(c.En)},
			{"COMMUNICATION.MS", int64(c.MS)},
			{"COMMUNICATION.NETMODE", int64(c.NetMode)},
			{"COMMUNICATION.NETTYPE", int64(c.NetType)},
			{"COMMUNICATION.STRENGTH", int64(c.Strength)},
		} {
			if err := nonNegative(n.name, n.n); err != nil {
				return nil, err
			}
		}
		for _, s := range []struct {
			name  string
			value string
			limit int
		}{
			{"COMMUNICATION.ICCID", c.ICCID, maxICCIDLen},
			{"COMMUNICATION.IMEI", c.IMEI, maxIMEILen},
			{"COMMUNICATION.IMSI", c.IMSI, maxIMSILen},
			{"COMMUNICATION.IPV4ADDR", c.IPV4Addr, maxIPAddrLen},
			{"COMMUNICATION.IPV6ADDR", c.IPV6Addr, maxIPAddrLen},
		} {
			if err := checkTelemetryString(s.name, s.value, s.limit); err != nil {
				return nil, err
			}
		}
		t.Communication = append(t.Communication, SIM{
			No:       c.No,
			En:       c.En,
			Enabled:  c.En != 0,
			ICCID:    c.ICCID,
			IMEI:     c.IMEI,
			IMSI:     c.IMSI,
			IPV4Addr: c.IPV4Addr,
			IPV6Addr: c.IPV6Addr,
			MS:       c.MS,
			NetMode:  c.NetMode,
			NetType:  c.NetType,
			Strength: c.Strength,
		})
	}
	if r.Fault != nil {
		if err := nonNegative("FAULT.TYPE", int64(r.Fault.Type)); err != nil {
			return nil, err
		}
		for _, n := range r.Fault.RecordFaults {
			if err := nonNegative("FAULT.RECORDFAULT", int64(n)); err != nil {
				return nil, err
			}
		}
		t.Fault = &Fault{Type: r.Fault.Type, RecordFaults: r.Fault.RecordFaults}
	}
	for name, v := range t.Temp {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("n9m: telemetry TEMP.%s is not finite", name)
		}
	}
	for name, v := range t.Voltage {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("n9m: telemetry VOLTAGE.%s is not finite", name)
		}
	}
	return t, nil
}
