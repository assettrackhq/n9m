// Command fake-mdvr pretends to be a Streamax MDVR speaking N9M, so that a server can
// be developed and tested without one on a desk.
//
// It connects out to a control server the way a real device does, keeps the session
// alive, reports telemetry, sends passenger counting events, and opens media
// connections back when it is asked for video. Its point is the misbehaviour: every
// firmware habit that a server has to survive is a flag, so the handling can be
// tested on purpose instead of in production.
//
//	fake-mdvr -server 127.0.0.1:21083 -counting 5s
//	fake-mdvr -server 127.0.0.1:21083 -task-full          # refuse every video request
//	fake-mdvr -server 127.0.0.1:21083 -stuck-slot         # one stream, then refuse forever
//	fake-mdvr -server 127.0.0.1:21083 -counting 5s -resend -reconnect 10s
//
// The video it sends is not decodable. The frame structure is real — parameter sets,
// one keyframe, then non-keyframe pictures, in Annex-B with real start codes — but the
// bodies are filler. It exercises a server's splitting, counting and timing, not a
// decoder.
package main

import (
	"flag"
	"log"
	"os"
	"time"
)

type config struct {
	server        string
	dsno          string
	keepalive     time.Duration
	telemetry     time.Duration
	counting      time.Duration
	reconnect     time.Duration
	live          time.Duration
	doors         int
	channels      int
	fps           float64
	playbackSpeed float64
	taskFull      bool
	stuckSlot     bool
	resend        bool
	oneKeyframe   bool
}

func main() {
	var cfg config
	flag.StringVar(&cfg.server, "server", "", "control server to connect to, as host:port (required)")
	flag.StringVar(&cfg.dsno, "dsno", "00E4006A50", "serial number to present in CONNECT")
	flag.DurationVar(&cfg.keepalive, "keepalive", 30*time.Second, "how often to send KEEPALIVE")
	flag.DurationVar(&cfg.telemetry, "telemetry", time.Minute, "how often to report telemetry, 0 to never")
	flag.DurationVar(&cfg.counting, "counting", 0, "how often to send a passenger counting event, 0 to never")
	flag.DurationVar(&cfg.reconnect, "reconnect", 0, "reconnect after this long when the connection drops, 0 to exit")
	flag.DurationVar(&cfg.live, "live", 30*time.Second, "how long to keep sending a live stream before closing it")
	flag.IntVar(&cfg.doors, "doors", 2, "how many doors the counting events come from")
	flag.IntVar(&cfg.channels, "channels", 4, "how many camera channels to report")
	flag.Float64Var(&cfg.fps, "fps", 15, "frame rate to report and to stream at")
	flag.Float64Var(&cfg.playbackSpeed, "playback-speed", 50, "how many times faster than real time playback runs")
	flag.BoolVar(&cfg.taskFull, "task-full", false, "answer every video request with ERRORCODE 26 TASK FULL")
	flag.BoolVar(&cfg.stuckSlot, "stuck-slot", false, "never free the media task slot once a stream has run")
	flag.BoolVar(&cfg.resend, "resend", false, "resend counting events the server has not acknowledged after reconnecting")
	flag.BoolVar(&cfg.oneKeyframe, "one-keyframe", true, "send a keyframe only at the start of a media session")
	flag.Parse()

	if cfg.server == "" {
		flag.Usage()
		os.Exit(2)
	}
	log.SetFlags(log.Ltime)
	log.SetPrefix(cfg.dsno + " ")

	d := newDevice(cfg)
	for {
		if err := d.run(); err != nil {
			log.Printf("control connection: %v", err)
		}
		if cfg.reconnect <= 0 {
			return
		}
		log.Printf("reconnecting in %s", cfg.reconnect)
		time.Sleep(cfg.reconnect)
	}
}
