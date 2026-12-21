package n9m

import (
	"errors"
	"strconv"
	"strings"
)

// The builders below produce the JSON that devices in the field were observed to
// accept, field order included. Frame the result with AppendFrame before writing it.

// AllChannels is the sentinel the STORM commands take instead of a channel mask when
// every channel is meant.
const AllChannels = 0x7fffffff

// FileTypeAll is the FILETYPE value that returns recordings of every type.
const FileTypeAll = 0xffff

// StorageMain selects the device's main storage. Asking for RFSTORAGE 1 answers with
// ERRORCODE 6 on every device tested, so there is nothing else to pass.
const StorageMain = 0

// ErrCommand means a command is missing something the device needs.
var ErrCommand = errors.New("n9m: incomplete command")

// ChannelMask turns a 1-based channel number into the bitmask the video commands
// take. It returns 0 for a channel below 1 or a mask that does not fit in an int.
func ChannelMask(channel int) int {
	if channel < 1 || channel >= strconv.IntSize {
		return 0
	}
	return 1 << (channel - 1)
}

func streamNameFor(name string, kind StreamKind) bool {
	return strings.HasPrefix(name, strconv.Itoa(int(kind))+"_") && printable(name, MaxStreamNameLen)
}

type command struct {
	Module    string `json:"MODULE"`
	Operation string `json:"OPERATION"`
	Parameter any    `json:"PARAMETER"`
	Session   string `json:"SESSION"`
}

// stormCommand is the same envelope with SESSION before PARAMETER, which is the order
// the STORM module was captured with.
type stormCommand struct {
	Module    string `json:"MODULE"`
	Operation string `json:"OPERATION"`
	Session   string `json:"SESSION"`
	Parameter any    `json:"PARAMETER"`
}

// A StreamType is the STREAMTYPE of a live request: the sub stream or the main
// one. Zero is the sub stream, so a request built without a stream choice keeps
// the old behaviour.
type StreamType int

// The stream types observed in captures: 0 is the lower-resolution sub stream,
// 1 the main stream.
const (
	StreamSub  StreamType = 0
	StreamMain StreamType = 1
)

// A LiveRequest asks the device to open a live stream back to the server.
type LiveRequest struct {
	Session string

	// Channel is the 1-based camera number.
	Channel int

	// Audio asks for the channel's audio. The device accepts it and the field has
	// never produced any: the media connection carries video only.
	Audio bool

	// IPAndPort is where the device should connect, as "host:port". It has to be an
	// address the device can reach from the mobile network.
	IPAndPort string

	// StreamName must be a StreamLive name; build it with StreamName.
	StreamName string

	// Stream chooses the sub or main stream, sent as STREAMTYPE. The zero value is
	// StreamSub.
	Stream StreamType
}

// RequestLive builds a live view request.
//
// The device opens one media connection per request and keeps a single media task
// slot: while a stream is running, or left behind by a connection that dropped, every
// further request answers ERRORCODE 26 "TASK FULL" until the device reboots. Closing
// the media connection frees the slot about a second later.
//
// On the earlier model the device sends exactly one keyframe per media session, at
// the start; an AD Plus 2.0 repeats a key frame about every 15 pictures. On the
// earlier model a viewer that joins later sees nothing until the stream is torn down
// and asked for again, which is why servers re-request live view every few seconds.
func RequestLive(req LiveRequest) ([]byte, error) {
	channel := ChannelMask(req.Channel)
	if channel == 0 || req.IPAndPort == "" || !streamNameFor(req.StreamName, StreamLive) {
		return nil, ErrCommand
	}
	audio := 0
	if req.Audio {
		audio = channel
	}
	return mustJSON(command{
		Module:    ModuleMediaStream,
		Operation: OpRequestAliveVideo,
		Parameter: struct {
			AudioValid int    `json:"AUDIOVALID"`
			Channel    int    `json:"CHANNEL"`
			IPAndPort  string `json:"IPANDPORT"`
			StreamName string `json:"STREAMNAME"`
			StreamType int    `json:"STREAMTYPE"`
		}{
			AudioValid: audio,
			Channel:    channel,
			IPAndPort:  req.IPAndPort,
			StreamName: req.StreamName,
			StreamType: int(req.Stream),
		},
		Session: req.Session,
	}), nil
}

// A PlaybackRequest asks the device to stream a recording back to the server.
type PlaybackRequest struct {
	Session string

	// Channel is sent as a plain number here, not as a bitmask. An AD Plus 2.0
	// played camera 1 back with CHANNEL 1, which fits both readings; one captured
	// request carried 13 for a single channel, which fits neither.
	Channel int

	// Start and End are device-local times; use FormatTime. The device ignores End and
	// streams to the end of the recording, so a server has to count frames and close
	// the media connection itself.
	Start string
	End   string

	IPAndPort string

	// StreamName must be a StreamPlayback name.
	StreamName string
}

// RequestPlayback builds a playback request.
//
// It only works on a real segment boundary: ask for a time in the middle of a
// recording and the device answers with an error. Call QueryFileList first and use the
// boundaries it gives. Playback also runs far faster than real time — tens of times
// faster — so the server, not the clock, decides when enough has arrived.
func RequestPlayback(req PlaybackRequest) ([]byte, error) {
	if req.Channel < 1 || req.Start == "" || req.End == "" || req.IPAndPort == "" || !streamNameFor(req.StreamName, StreamPlayback) {
		return nil, ErrCommand
	}
	return mustJSON(command{
		Module:    ModuleMediaStream,
		Operation: OpRequestRemotePlayback,
		Parameter: struct {
			Channel    int    `json:"CHANNEL"`
			StartTime  string `json:"STARTTIME"`
			EndTime    string `json:"ENDTIME"`
			IPAndPort  string `json:"IPANDPORT"`
			StreamName string `json:"STREAMNAME"`
			StreamType int    `json:"STREAMTYPE"`
			VideoType  int    `json:"VIDEOTYPE"`
			PBST       int    `json:"PBST"`
		}{
			Channel:    req.Channel,
			StartTime:  req.Start,
			EndTime:    req.End,
			IPAndPort:  req.IPAndPort,
			StreamName: req.StreamName,
			StreamType: 1,
			VideoType:  2,
			PBST:       0,
		},
		Session: req.Session,
	}), nil
}

// StopPlayback tells the device to stop a playback stream. PALYBACKCMD is the
// firmware's spelling.
//
// There is no counterpart for live view: the only way to stop a live stream is to
// close the media connection. The device answers ERRORCODE 40 NO TASK when the
// playback has already ended.
func StopPlayback(session string, channel int, streamName string) []byte {
	return mustJSON(command{
		Module:    ModuleMediaStream,
		Operation: OpControlRemotePlayback,
		Parameter: struct {
			Channel     int    `json:"CHANNEL"`
			PlaybackCmd int    `json:"PALYBACKCMD"`
			PT          int    `json:"PT"`
			StreamName  string `json:"STREAMNAME"`
		}{
			Channel:     channel,
			PlaybackCmd: 0,
			PT:          4,
			StreamName:  streamName,
		},
		Session: session,
	})
}

// GetCalendar asks which days hold recordings. Serial is an id of the caller's
// choosing that comes back in the answer, and channel is a mask or AllChannels.
//
// The device refuses the command with ERRORCODE 42 when either SERIAL or
// TIMEZONEOFFSET is absent. timezoneOffset is read as the device clock's offset
// in minutes east of UTC: 180 from a recorder set to UTC+3 is answered. A capture
// from another server carried 780, so how the device uses it is unconfirmed.
//
// The RFSTORAGE 0 with STREAMTYPE 1 below is the only combination that returns
// anything: RFSTORAGE 1 answers ERRORCODE 6, and STREAMTYPE 0 answers with an empty
// calendar.
func GetCalendar(session string, serial, channel, timezoneOffset int) []byte {
	return mustJSON(stormCommand{
		Module:    ModuleStorm,
		Operation: OpGetCalendar,
		Session:   session,
		Parameter: struct {
			CalendarType   int `json:"CALENDARTYPE"`
			Serial         int `json:"SERIAL"`
			Channel        int `json:"CHANNEL"`
			TimezoneOffset int `json:"TIMEZONEOFFSET"`
			StreamType     int `json:"STREAMTYPE"`
			FileType       int `json:"FILETYPE"`
			RFStorage      int `json:"RFSTORAGE"`
		}{
			CalendarType:   2,
			Serial:         serial,
			Channel:        channel,
			TimezoneOffset: timezoneOffset,
			StreamType:     1,
			FileType:       FileTypeAll,
			RFStorage:      StorageMain,
		},
	})
}

// QueryFileList asks for the recordings in a window. Start and end are device-local
// times; use FormatTime. The answer comes back on the control connection with the same
// SERIAL, which is the only way to match it to the question.
func QueryFileList(session string, serial, channel int, start, end string) ([]byte, error) {
	if start == "" || end == "" {
		return nil, ErrCommand
	}
	return mustJSON(stormCommand{
		Module:    ModuleStorm,
		Operation: OpQueryFileList,
		Session:   session,
		Parameter: struct {
			Serial     int    `json:"SERIAL"`
			StartTime  string `json:"STARTTIME"`
			EndTime    string `json:"ENDTIME"`
			Channel    int    `json:"CHANNEL"`
			StreamType int    `json:"STREAMTYPE"`
			FileType   int    `json:"FILETYPE"`
			RFStorage  int    `json:"RFSTORAGE"`
		}{
			Serial:     serial,
			StartTime:  start,
			EndTime:    end,
			Channel:    channel,
			StreamType: 1,
			FileType:   FileTypeAll,
			RFStorage:  StorageMain,
		},
	}), nil
}

// GetChannelConfig asks for the channel configuration. The "?" strings are
// placeholders the device overwrites with its own values, in place, inside PARAMETER.
// Send it once after CONNECT: the frame rates in the answer are what the media
// channel's missing timestamps have to be reconstructed from.
func GetChannelConfig(session string) []byte {
	return mustJSON(command{
		Module:    ModuleConfig,
		Operation: OpGet,
		Parameter: struct {
			MDVR struct {
				TimeP string `json:"TIMEP"`
				Main  string `json:"MAIN"`
				DOSD  string `json:"DOSD"`
			} `json:"MDVR"`
		}{
			MDVR: struct {
				TimeP string `json:"TIMEP"`
				Main  string `json:"MAIN"`
				DOSD  string `json:"DOSD"`
			}{TimeP: "?", Main: "?", DOSD: "?"},
		},
		Session: session,
	})
}
