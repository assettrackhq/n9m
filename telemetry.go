package n9m

import (
	"encoding/json"
	"fmt"
	"time"
)

// Telemetry is the periodic device report: disks, cameras, recording state, power and
// faults. It is not a position report — the only thing in it that touches the GPS is
// how many satellites the receiver sees. Positions come over JT/T 808 on the device's
// second server slot, which is what the vendor's own platform does too.
//
// The report carries no MODULE and its fields sit at the root of the JSON.
type Telemetry struct {
	// TaskID has to go back in the acknowledgement.
	TaskID string

	// Time is the device clock as epoch seconds, so this one is unambiguous. It is zero
	// when the report carries no TIME and otherwise falls in MinYear..MaxYear.
	Time time.Time

	// Satellites is GPS.PLANNET, the satellites in view.
	Satellites int

	Storage       []StorageSlot
	Camera        Camera
	Records       []RecordGroup
	DevStatus     []DevStatus
	Communication []SIM

	// Temp and Voltage are reported as named numbers. Unconfirmed: the scale. Values
	// are carried through as they arrived, undivided.
	Temp    map[string]float64
	Voltage map[string]float64

	// Fault is present only when the device reports one. Unconfirmed: what the type
	// numbers mean.
	Fault *Fault
}

// A StorageSlot is one disk or card.
type StorageSlot struct {
	No          int
	FreeSize    int64
	Status      int
	SurplusTime int
}

// Camera is how many channels the device has and their combined state.
type Camera struct {
	Channels int
	Status   int
}

// A RecordGroup is the recording state of one group of channels.
type RecordGroup struct {
	Group  int
	Status int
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
	No      int
	Enabled bool
	ICCID   string
}

// A Fault is a reported malfunction. Unconfirmed: the type numbering.
type Fault struct {
	Type         int
	RecordFaults []int
}

// Telemetry decodes a telemetry report.
func (m *Message) Telemetry() (*Telemetry, error) {
	if m.Kind() != KindTelemetry {
		return nil, fmt.Errorf("n9m: %s is not a telemetry report", m.Kind())
	}
	var r struct {
		TaskID string `json:"TASKID"`
		Time   *int64 `json:"TIME"`
		GPS    struct {
			Plannet int `json:"PLANNET"`
		} `json:"GPS"`
		Storage []struct {
			No          int   `json:"NO"`
			FreeSize    int64 `json:"FREESIZE"`
			Status      int   `json:"STATUS"`
			SurplusTime int   `json:"SURPLUSTIME"`
		} `json:"STORAGE"`
		Camera struct {
			Chn    int `json:"CHN"`
			Status int `json:"STATUS"`
		} `json:"CAMERA"`
		Record []struct {
			Group  int `json:"GROUP"`
			Status int `json:"STATUS"`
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
			No    int    `json:"NO"`
			En    int    `json:"EN"`
			ICCID string `json:"ICCID"`
		} `json:"COMMUNICATION"`
	}
	if err := json.Unmarshal(m.raw, &r); err != nil {
		return nil, fmt.Errorf("n9m: decode telemetry: %w", err)
	}

	t := &Telemetry{
		TaskID:     r.TaskID,
		Satellites: r.GPS.Plannet,
		Camera:     Camera{Channels: r.Camera.Chn, Status: r.Camera.Status},
		Temp:       r.Temp,
		Voltage:    r.Voltage,
	}
	if r.Time != nil {
		first := time.Date(MinYear, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
		past := time.Date(MaxYear+1, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
		if *r.Time < first || *r.Time >= past {
			return nil, fmt.Errorf("n9m: telemetry TIME %d outside the years %d..%d", *r.Time, MinYear, MaxYear)
		}
		t.Time = time.Unix(*r.Time, 0).UTC()
	}
	for _, s := range r.Storage {
		t.Storage = append(t.Storage, StorageSlot(s))
	}
	for _, g := range r.Record {
		t.Records = append(t.Records, RecordGroup(g))
	}
	for _, d := range r.DevStatus {
		t.DevStatus = append(t.DevStatus, DevStatus(d))
	}
	for _, c := range r.Communication {
		t.Communication = append(t.Communication, SIM{No: c.No, Enabled: c.En != 0, ICCID: c.ICCID})
	}
	if r.Fault != nil {
		t.Fault = &Fault{Type: r.Fault.Type, RecordFaults: r.Fault.RecordFaults}
	}
	return t, nil
}
