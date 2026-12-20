package n9m_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/assettrackhq/n9m"
)

func testEpoch(n int64) time.Time { return time.Unix(n, 0).UTC() }

func parsePayload(t *testing.T, payload string) *n9m.Message {
	t.Helper()
	m, err := n9m.Parse([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// The AD Plus 2.0 reports are partial: each block appears only when it changed, so the
// golden test checks both the values of a block and that an absent block stays nil.
func TestTelemetryADPlus2Samples(t *testing.T) {
	const (
		chip  = "00D2000001"
		model = "ADPLUS2.0-STANDARD"
	)
	dev := func() *n9m.DevInfo {
		return &n9m.DevInfo{Chip: chip, Model: model}
	}

	samples := []struct {
		file string
		want *n9m.Telemetry
	}{
		{
			"telemetry-01.json",
			&n9m.Telemetry{
				TaskID: "network_task_1739870103186455",
				Time:   testEpoch(1739870103),
				Dev:    dev(),
				PowerInfo: &n9m.PowerInfo{
					AccStatus:     0,
					AccStatusTime: testEpoch(1739870103),
				},
			},
		},
		{
			"telemetry-02.json",
			&n9m.Telemetry{
				TaskID: "network_task_1739870362398528",
				Time:   testEpoch(1739870362),
				Dev:    dev(),
				GPS:    &n9m.GPS{Antenna: 3, Status: 1},
				PowerInfo: &n9m.PowerInfo{
					AccStatus:      1,
					AccStatusTime:  testEpoch(1739870062),
					PowerOffReason: 12,
					PowerOnTime:    testEpoch(1739870062),
				},
				HDD: []n9m.HDDSlot{
					{HFE: 1, No: 0},
					{HFE: 1, No: 1},
					{HFE: 1, No: 2},
					{HFE: 1, No: 3},
				},
				WiFi:      []n9m.WiFi{{En: 1, Status: 8}},
				HasCamera: true,
				Camera: n9m.Camera{
					Channels: 15,
					Status:   12,
				},
				Records: []n9m.RecordGroup{
					{Group: 0, Status: 3, Stream: 0},
					{Group: 0, Status: 0, Stream: 1},
					{Group: 1, Status: 0, Stream: 0},
					{Group: 1, Status: 0, Stream: 1},
					{Group: 2, Status: 0, Stream: 0},
					{Group: 2, Status: 0, Stream: 1},
				},
				Temp:    map[string]float64{"RTC": 3700},
				Voltage: map[string]float64{"MAIN": 1240},
				Communication: []n9m.SIM{
					{},
				},
			},
		},
		{
			"telemetry-03.json",
			&n9m.Telemetry{
				TaskID: "network_task_1739870363490495",
				Time:   testEpoch(1739870363),
				Dev:    dev(),
				Fault:  &n9m.Fault{Type: 1},
			},
		},
		{
			"telemetry-04.json",
			&n9m.Telemetry{
				TaskID:  "network_task_1739870393098482",
				Time:    testEpoch(1739870393),
				Dev:     dev(),
				Temp:    map[string]float64{"RTC": 3800},
				Voltage: map[string]float64{"MAIN": 1240},
			},
		},
		{
			"telemetry-05.json",
			&n9m.Telemetry{
				TaskID: "network_task_1739870394137127",
				Time:   testEpoch(1739870394),
				Dev:    dev(),
				GPS:    &n9m.GPS{Antenna: 3, Status: 1},
				Storage: []n9m.StorageSlot{
					{
						No:          0,
						FreeSize:    57646514176,
						Status:      6,
						SurplusTime: 45853,
						Health:      0,
						PortAddr:    2,
						TotalSize:   63149441024,
						Type:        1,
						User:        1,
					},
					{
						No:          1,
						FreeSize:    57713623040,
						Status:      5,
						SurplusTime: 45906,
						Health:      0,
						PortAddr:    3,
						TotalSize:   63149441024,
						Type:        1,
						User:        1,
					},
				},
				WiFi:      []n9m.WiFi{{En: 1, Status: 8}},
				HasCamera: true,
				Camera: n9m.Camera{
					Channels: 15,
					Status:   12,
				},
				Communication: []n9m.SIM{{}},
			},
		},
		{
			"telemetry-06.json",
			&n9m.Telemetry{
				TaskID: "network_task_1739870424747164",
				Time:   testEpoch(1739870424),
				Dev:    dev(),
				Storage: []n9m.StorageSlot{
					{No: 0, FreeSize: 57579405312, SurplusTime: 45800},
				},
				Communication: []n9m.SIM{{}},
			},
		},
		{
			"telemetry-07.json",
			&n9m.Telemetry{
				TaskID:        "network_task_1739870455348116",
				Time:          testEpoch(1739870455),
				Dev:           dev(),
				GPS:           &n9m.GPS{},
				Communication: []n9m.SIM{{}},
			},
		},
		{
			"telemetry-08.json",
			&n9m.Telemetry{
				TaskID: "network_task_1739870487356558",
				Time:   testEpoch(1739870487),
				Dev:    dev(),
				TimeCalib: &n9m.TimeCalib{
					BeforeTime: testEpoch(1739870481),
					AfterTime:  testEpoch(1739870486),
				},
			},
		},
		{
			"telemetry-09.json",
			&n9m.Telemetry{
				TaskID:        "network_task_1739870644507419",
				Time:          testEpoch(1739870644),
				Dev:           dev(),
				Communication: []n9m.SIM{{Strength: 4}},
			},
		},
		{
			"telemetry-10.json",
			&n9m.Telemetry{
				TaskID: "network_task_1739870889456955",
				Time:   testEpoch(1739870889),
				Dev:    dev(),
				Storage: []n9m.StorageSlot{
					{No: 0, FreeSize: 56908316672, SurplusTime: 45266},
				},
				WiFi:          []n9m.WiFi{{En: 2, Status: 0, Strength: 5}},
				Communication: []n9m.SIM{{}},
			},
		},
	}

	for _, tt := range samples {
		t.Run(tt.file, func(t *testing.T) {
			m := parseFile(t, "testdata/adplus2/"+tt.file)
			got, err := m.Telemetry()
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("telemetry mismatch\n got: %+v\nwant: %+v", got, tt.want)
			}
		})
	}
}

func TestTelemetryEpochBounds(t *testing.T) {
	first := time.Date(n9m.MinYear, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	past := time.Date(n9m.MaxYear+1, 1, 1, 0, 0, 0, 0, time.UTC).Unix()

	fields := []struct {
		name   string
		format string
	}{
		{"TIME", `{"TASKID":"1","TIME":%s}`},
		{"ACCSTATUSTIME", `{"TASKID":"1","POWERINFO":{"ACCSTATUSTIME":%s}}`},
		{"POWERONTIME", `{"TASKID":"1","POWERINFO":{"POWERONTIME":%s}}`},
		{"BEFORETIME", `{"TASKID":"1","TIMECALIB":{"BEFORETIME":%s}}`},
		{"AFTERTIME", `{"TASKID":"1","TIMECALIB":{"AFTERTIME":%s}}`},
	}

	bad := []struct {
		name  string
		value string
	}{
		{"zero", "0"},
		{"negative", "-1"},
		{"before MinYear", fmt.Sprint(first - 1)},
		{"after MaxYear", fmt.Sprint(past)},
		{"max int64", "9223372036854775807"},
		{"min int64", "-9223372036854775808"},
		{"not an integer", "1757669400.5"},
		{"overflow", "1e30"},
	}
	for _, field := range fields {
		for _, b := range bad {
			t.Run(field.name+"/"+b.name, func(t *testing.T) {
				m := parsePayload(t, fmt.Sprintf(field.format, b.value))
				_, err := m.Telemetry()
				if err == nil {
					t.Fatalf("%s %s was accepted", field.name, b.value)
				}
				if !strings.HasPrefix(err.Error(), "n9m: ") {
					t.Errorf("error %q is not prefixed n9m: ", err)
				}
			})
		}
		for _, v := range []int64{first, past - 1} {
			t.Run(fmt.Sprintf("%s/%d", field.name, v), func(t *testing.T) {
				m := parsePayload(t, fmt.Sprintf(field.format, fmt.Sprint(v)))
				if _, err := m.Telemetry(); err != nil {
					t.Errorf("%s %d rejected: %v", field.name, v, err)
				}
			})
		}
	}
}

// A present block with an omitted epoch field keeps the zero time rather than failing.
func TestTelemetryAbsentEpochFields(t *testing.T) {
	m := parsePayload(t, `{"TASKID":"1","POWERINFO":{"ACCSTATUS":1},"TIMECALIB":{}}`)
	tm, err := m.Telemetry()
	if err != nil {
		t.Fatal(err)
	}
	if tm.PowerInfo == nil {
		t.Fatal("POWERINFO block dropped")
	}
	if !tm.PowerInfo.AccStatusTime.IsZero() || !tm.PowerInfo.PowerOnTime.IsZero() {
		t.Errorf("power times %v, %v", tm.PowerInfo.AccStatusTime, tm.PowerInfo.PowerOnTime)
	}
	if tm.TimeCalib == nil {
		t.Fatal("TIMECALIB block dropped")
	}
	if !tm.TimeCalib.BeforeTime.IsZero() || !tm.TimeCalib.AfterTime.IsZero() {
		t.Errorf("calibration times %v, %v", tm.TimeCalib.BeforeTime, tm.TimeCalib.AfterTime)
	}
}

func TestTelemetryPreservesEmptySlicesAndCameraPresence(t *testing.T) {
	m := parsePayload(t, `{"TASKID":"1","HDD":[],"WIFI":[],"STORAGE":[],"RECORD":[],"DEVSTATUS":[],"COMMUNICATION":[],"CAMERA":{}}`)
	tm, err := m.Telemetry()
	if err != nil {
		t.Fatal(err)
	}
	if tm.HDD == nil || len(tm.HDD) != 0 {
		t.Errorf("HDD [] became %#v", tm.HDD)
	}
	if tm.WiFi == nil || len(tm.WiFi) != 0 {
		t.Errorf("WIFI [] became %#v", tm.WiFi)
	}
	if tm.Storage == nil || len(tm.Storage) != 0 {
		t.Errorf("STORAGE [] became %#v", tm.Storage)
	}
	if tm.Records == nil || len(tm.Records) != 0 {
		t.Errorf("RECORD [] became %#v", tm.Records)
	}
	if tm.DevStatus == nil || len(tm.DevStatus) != 0 {
		t.Errorf("DEVSTATUS [] became %#v", tm.DevStatus)
	}
	if tm.Communication == nil || len(tm.Communication) != 0 {
		t.Errorf("COMMUNICATION [] became %#v", tm.Communication)
	}
	if !tm.HasCamera {
		t.Error("CAMERA {} dropped")
	}
	if tm.Camera != (n9m.Camera{}) {
		t.Errorf("CAMERA {} became %+v", tm.Camera)
	}

	for _, payload := range []string{
		`{"TASKID":"1"}`,
		`{"TASKID":"1","CAMERA":null}`,
	} {
		m := parsePayload(t, payload)
		tm, err := m.Telemetry()
		if err != nil {
			t.Fatal(err)
		}
		if tm.HDD != nil || tm.WiFi != nil || tm.Storage != nil || tm.Records != nil || tm.DevStatus != nil || tm.Communication != nil {
			t.Errorf("%s: absent slices became %#v %#v %#v %#v %#v %#v", payload, tm.HDD, tm.WiFi, tm.Storage, tm.Records, tm.DevStatus, tm.Communication)
		}
		if tm.HasCamera {
			t.Errorf("%s: absent CAMERA reported present", payload)
		}
	}
}

func TestTelemetryRejectsBadValues(t *testing.T) {
	for _, tt := range []struct {
		name    string
		payload string
	}{
		{"negative DEVTYPE", `{"TASKID":"1","DEV":{"DEVTYPE":-1}}`},
		{"negative GPS antenna", `{"TASKID":"1","GPS":{"ANTENNA":-1}}`},
		{"negative GPS plan net", `{"TASKID":"1","GPS":{"PLANNET":-1}}`},
		{"negative GPS source", `{"TASKID":"1","GPS":{"SOURCE":-1}}`},
		{"negative GPS status", `{"TASKID":"1","GPS":{"STATUS":-1}}`},
		{"negative ACCSTATUS", `{"TASKID":"1","POWERINFO":{"ACCSTATUS":-1}}`},
		{"negative POWEROFFREASON", `{"TASKID":"1","POWERINFO":{"POWEROFFREASON":-1}}`},
		{"negative HFE", `{"TASKID":"1","HDD":[{"HFE":-1}]}`},
		{"negative HDD slot", `{"TASKID":"1","HDD":[{"NO":-1}]}`},
		{"negative HDD status", `{"TASKID":"1","HDD":[{"STATUS":-1}]}`},
		{"negative WIFI EN", `{"TASKID":"1","WIFI":[{"EN":-1}]}`},
		{"negative WIFI status", `{"TASKID":"1","WIFI":[{"STATUS":-1}]}`},
		{"negative WIFI strength", `{"TASKID":"1","WIFI":[{"STRENGTH":-1}]}`},
		{"negative STORAGE slot", `{"TASKID":"1","STORAGE":[{"NO":-1}]}`},
		{"negative FREESIZE", `{"TASKID":"1","STORAGE":[{"FREESIZE":-1}]}`},
		{"negative STORAGE status", `{"TASKID":"1","STORAGE":[{"STATUS":-1}]}`},
		{"negative SURPLUSTIME", `{"TASKID":"1","STORAGE":[{"SURPLUSTIME":-1}]}`},
		{"negative HEALTH", `{"TASKID":"1","STORAGE":[{"HEALTH":-1}]}`},
		{"negative PORTADDR", `{"TASKID":"1","STORAGE":[{"PORTADDR":-1}]}`},
		{"negative TOTALSIZE", `{"TASKID":"1","STORAGE":[{"TOTALSIZE":-1}]}`},
		{"negative STORAGE type", `{"TASKID":"1","STORAGE":[{"TYPE":-1}]}`},
		{"negative USER", `{"TASKID":"1","STORAGE":[{"USER":-1}]}`},
		{"negative CAMERA channels", `{"TASKID":"1","CAMERA":{"CHN":-1}}`},
		{"negative CAMERA status", `{"TASKID":"1","CAMERA":{"STATUS":-1}}`},
		{"negative CAMERA VS", `{"TASKID":"1","CAMERA":{"VS":-1}}`},
		{"negative RECORD group", `{"TASKID":"1","RECORD":[{"GROUP":-1}]}`},
		{"negative RECORD status", `{"TASKID":"1","RECORD":[{"STATUS":-1}]}`},
		{"negative RECORD stream", `{"TASKID":"1","RECORD":[{"STREAM":-1}]}`},
		{"negative DEVSTATUS type", `{"TASKID":"1","DEVSTATUS":[{"TYPE":-1}]}`},
		{"negative DEVSTATUS addr", `{"TASKID":"1","DEVSTATUS":[{"ADDR":-1}]}`},
		{"negative DEVSTATUS status", `{"TASKID":"1","DEVSTATUS":[{"STATUS":-1}]}`},
		{"negative COMMUNICATION slot", `{"TASKID":"1","COMMUNICATION":[{"NO":-1}]}`},
		{"negative COMMUNICATION EN", `{"TASKID":"1","COMMUNICATION":[{"EN":-1}]}`},
		{"negative MS", `{"TASKID":"1","COMMUNICATION":[{"MS":-1}]}`},
		{"negative NETMODE", `{"TASKID":"1","COMMUNICATION":[{"NETMODE":-1}]}`},
		{"negative NETTYPE", `{"TASKID":"1","COMMUNICATION":[{"NETTYPE":-1}]}`},
		{"negative COMMUNICATION strength", `{"TASKID":"1","COMMUNICATION":[{"STRENGTH":-1}]}`},
		{"negative FAULT type", `{"TASKID":"1","FAULT":{"TYPE":-1}}`},
		{"negative RECORDFAULT", `{"TASKID":"1","FAULT":{"TYPE":1,"RECORDFAULT":[-1]}}`},
		{"non-integer camera status", `{"TASKID":"1","CAMERA":{"STATUS":1.5}}`},
		{"storage size overflow", `{"TASKID":"1","STORAGE":[{"FREESIZE":1e30}]}`},
		{"temperature overflow", `{"TASKID":"1","TEMP":{"RTC":1e999}}`},
		{"voltage overflow", `{"TASKID":"1","VOLTAGE":{"MAIN":1e999}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := parsePayload(t, tt.payload)
			tm, err := m.Telemetry()
			if err == nil {
				t.Fatalf("accepted %+v", tm)
			}
			if !strings.HasPrefix(err.Error(), "n9m: ") {
				t.Errorf("error %q is not prefixed n9m: ", err)
			}
		})
	}
}

func TestTelemetryRejectsBadStrings(t *testing.T) {
	for _, tt := range []struct {
		name    string
		payload string
	}{
		{"DEV ADDR with space", `{"TASKID":"1","DEV":{"ADDR":"some where"}}`},
		{"DEV ADDR too long", `{"TASKID":"1","DEV":{"ADDR":"` + strings.Repeat("A", 65) + `"}}`},
		{"DEV CHIP with newline", `{"TASKID":"1","DEV":{"CHIP":"00D2\n000001"}}`},
		{"DEV CHIP too long", `{"TASKID":"1","DEV":{"CHIP":"` + strings.Repeat("A", n9m.MaxDSNOLen+1) + `"}}`},
		{"DEV DEVMODEL non-ASCII", `{"TASKID":"1","DEV":{"DEVMODEL":"ADPLUS2.0-\u00e9"}}`},
		{"DEV DEVMODEL too long", `{"TASKID":"1","DEV":{"DEVMODEL":"` + strings.Repeat("A", 65) + `"}}`},
		{"SIM ICCID with escape", `{"TASKID":"1","COMMUNICATION":[{"ICCID":"8986\u001b"}]}`},
		{"SIM ICCID too long", `{"TASKID":"1","COMMUNICATION":[{"ICCID":"` + strings.Repeat("A", 33) + `"}]}`},
		{"SIM IMEI with NUL", `{"TASKID":"1","COMMUNICATION":[{"IMEI":"123\u0000456"}]}`},
		{"SIM IMEI too long", `{"TASKID":"1","COMMUNICATION":[{"IMEI":"` + strings.Repeat("A", 33) + `"}]}`},
		{"SIM IMSI with space", `{"TASKID":"1","COMMUNICATION":[{"IMSI":"123 456"}]}`},
		{"SIM IMSI too long", `{"TASKID":"1","COMMUNICATION":[{"IMSI":"` + strings.Repeat("A", 33) + `"}]}`},
		{"SIM IPV4ADDR with newline", `{"TASKID":"1","COMMUNICATION":[{"IPV4ADDR":"10.0.0.1\n"}]}`},
		{"SIM IPV4ADDR too long", `{"TASKID":"1","COMMUNICATION":[{"IPV4ADDR":"` + strings.Repeat("A", 65) + `"}]}`},
		{"SIM IPV6ADDR with space", `{"TASKID":"1","COMMUNICATION":[{"IPV6ADDR":":: 1"}]}`},
		{"SIM IPV6ADDR too long", `{"TASKID":"1","COMMUNICATION":[{"IPV6ADDR":"` + strings.Repeat("A", 65) + `"}]}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := parsePayload(t, tt.payload)
			tm, err := m.Telemetry()
			if err == nil {
				t.Fatalf("accepted %+v", tm)
			}
			if !strings.HasPrefix(err.Error(), "n9m: ") {
				t.Errorf("error %q is not prefixed n9m: ", err)
			}
		})
	}
}

// A negative temperature is a reading, not a counter; the maps keep it as sent.
func TestTelemetryKeepsSignedMeasurements(t *testing.T) {
	m := parsePayload(t, `{"TASKID":"1","TEMP":{"RTC":-3700},"VOLTAGE":{"MAIN":1240}}`)
	tm, err := m.Telemetry()
	if err != nil {
		t.Fatal(err)
	}
	if tm.Temp["RTC"] != -3700 || tm.Voltage["MAIN"] != 1240 {
		t.Errorf("temp %v voltage %v", tm.Temp, tm.Voltage)
	}
}
