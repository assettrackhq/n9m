package n9m_test

import (
	"errors"
	"log"
	"net"
	"time"

	"github.com/assettrackhq/n9m"
)

// Example reads one device's control connection: it answers the handshake and the
// keepalives, and reports passenger counting events once.
func Example() {
	conn, err := net.Dial("tcp", "127.0.0.1:21083")
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	// Times on the wire are device-local with no offset, so the zone comes from the
	// fleet's own records.
	deviceZone := time.UTC
	seen := map[string]bool{}

	frames := n9m.NewFrameReader(conn)
	for {
		payload, err := frames.Next()
		if err != nil {
			log.Fatal(err)
		}
		m, err := n9m.Parse(payload)
		if errors.Is(err, n9m.ErrNotJSON) {
			continue // the control channel carries binary pings too
		} else if err != nil {
			log.Fatal(err)
		}

		switch m.Kind() {
		case n9m.KindConnect:
			send(conn, n9m.AckConnect(m.Session))
		case n9m.KindKeepalive:
			send(conn, n9m.AckKeepalive(m.Session))
		case n9m.KindTelemetry:
			report, err := m.Telemetry()
			if err != nil {
				log.Fatal(err)
			}
			send(conn, n9m.AckTelemetry(report.TaskID))
		case n9m.KindCounting:
			event, err := m.Counting(deviceZone)
			if err != nil {
				log.Fatal(err)
			}
			send(conn, n9m.AckCounting(m.Session, event.CmdNo))
			// The device sends delivered events again after a reconnect, byte for
			// byte, and CMDNO restarts, so the raw event is the only safe key.
			if fingerprint := event.Fingerprint(); !seen[fingerprint] {
				seen[fingerprint] = true
				log.Printf("%d on, %d off at the %s door", event.On, event.Off, event.Door())
			}
		}
	}
}

func send(conn net.Conn, payload []byte) {
	frame, err := n9m.AppendFrame(nil, payload)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := conn.Write(frame); err != nil {
		log.Fatal(err)
	}
}
