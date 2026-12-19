package n9m

import "encoding/json"

// The payloads below are byte-for-byte what devices in the field were observed to
// accept, field order included. A device that does not get its answer reconnects, and
// an unanswered counting event is sent again.

type ackResponse struct {
	ErrorCause string `json:"ERRORCAUSE"`
	ErrorCode  int    `json:"ERRORCODE"`
}

type ack struct {
	Module    string      `json:"MODULE"`
	Operation string      `json:"OPERATION"`
	Response  ackResponse `json:"RESPONSE"`
	Session   string      `json:"SESSION"`
}

// AckConnect answers CONNECT. Send it only for a serial you recognise: refusing to
// answer is the only way to turn a device away.
func AckConnect(session string) []byte {
	return mustJSON(ack{
		Module:    ModuleCertificate,
		Operation: OpConnect,
		Session:   session,
	})
}

// AckKeepalive answers KEEPALIVE.
func AckKeepalive(session string) []byte {
	return mustJSON(ack{
		Module:    ModuleCertificate,
		Operation: OpKeepalive,
		Session:   session,
	})
}

// AckTelemetry answers a telemetry report. It carries the TASKID back and no module,
// the same shape the report arrived in.
func AckTelemetry(taskID string) []byte {
	return mustJSON(struct {
		TaskID string `json:"TASKID"`
		Status int    `json:"STATUS"`
	}{TaskID: taskID, Status: 0})
}

// AckCounting answers a counting event. CmdNo comes from the event: without it the
// device repeats the event on its next connection.
func AckCounting(session string, cmdNo int) []byte {
	return mustJSON(struct {
		Module    string `json:"MODULE"`
		Session   string `json:"SESSION"`
		Operation string `json:"OPERATION"`
		Response  struct {
			ErrorCode  int    `json:"ERRORCODE"`
			ErrorCause string `json:"ERRORCAUSE"`
			CmdNo      int    `json:"CMDNO"`
		} `json:"RESPONSE"`
	}{
		Module:    ModuleDevEmm,
		Session:   session,
		Operation: OpUppStatistics,
		Response: struct {
			ErrorCode  int    `json:"ERRORCODE"`
			ErrorCause string `json:"ERRORCAUSE"`
			CmdNo      int    `json:"CMDNO"`
		}{CmdNo: cmdNo},
	})
}

// AckCreateStream answers the handshake on a media connection. What the device sends
// after it is either raw H.264 or framed type 0x0200 pictures; read it with
// MediaReader.
func AckCreateStream(session, streamName string) []byte {
	return mustJSON(struct {
		Module    string `json:"MODULE"`
		Operation string `json:"OPERATION"`
		Response  struct {
			ErrorCode  int    `json:"ERRORCODE"`
			StreamName string `json:"STREAMNAME"`
		} `json:"RESPONSE"`
		Session string `json:"SESSION"`
	}{
		Module:    ModuleCertificate,
		Operation: OpCreateStream,
		Response: struct {
			ErrorCode  int    `json:"ERRORCODE"`
			StreamName string `json:"STREAMNAME"`
		}{StreamName: streamName},
		Session: session,
	})
}

// mustJSON marshals one of this package's own types: strings, ints and structs of
// them, which encoding/json cannot fail on.
func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic("n9m: unreachable: " + err.Error())
	}
	return b
}
