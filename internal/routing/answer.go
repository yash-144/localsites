package routing

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/miekg/dns"
)

type closers []io.Closer

func (c closers) Close() error {
	for _, closer := range c {
		_ = closer.Close()
	}
	return nil
}

// answerAddresses serves .start lookups and pages inside this process. The web
// addresses after the first are extras, such as IPv6, that a computer may lack.
func answerAddresses(lookups string, web []string, target *url.URL) (io.Closer, error) {
	var open closers
	packet, err := net.ListenPacket("udp", lookups)
	if err != nil {
		return nil, err
	}
	open = append(open, packet)
	// Long answers and some tools use TCP. Ours are short, so this is optional.
	if stream, err := net.Listen("tcp", packet.LocalAddr().String()); err == nil {
		open = append(open, stream)
		go dns.ActivateAndServe(stream, nil, dns.HandlerFunc(DNS))
	}
	server := &http.Server{Handler: Gateway(target), ReadHeaderTimeout: 3 * time.Second}
	open = append(open, server)
	for i, address := range web {
		listener, err := net.Listen("tcp", address)
		if err != nil && i == 0 {
			_ = open.Close()
			return nil, err
		}
		if err == nil {
			open = append(open, listener)
			go server.Serve(listener)
		}
	}
	go dns.ActivateAndServe(nil, packet, dns.HandlerFunc(DNS))
	return open, nil
}

// keepAnswering opens the addresses while they're wanted and closes them when
// they aren't. If another program holds a port, it keeps trying.
func keepAnswering(ctx context.Context, every time.Duration, wanted func() bool, open func() (io.Closer, error)) {
	var running io.Closer
	defer func() {
		if running != nil {
			_ = running.Close()
		}
	}()
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if want := wanted(); want && running == nil {
			if opened, err := open(); err == nil {
				running = opened
			}
		} else if !want && running != nil {
			_ = running.Close()
			running = nil
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
