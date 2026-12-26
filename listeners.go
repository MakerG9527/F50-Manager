package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

type endpoint struct {
	address string
	device  string
}

// Only the primary listener is mandatory. Extra interfaces may come up after procd.
func endpoints(primary, extra string) ([]endpoint, error) {
	all := []string{primary}
	if extra != "" {
		all = append(all, strings.Split(extra, ",")...)
	}
	// Linux permits distinct SO_BINDTODEVICE sockets for the same address.
	// A device-independent socket would overlap every one of those sockets.
	seen := map[netip.AddrPort]map[string]bool{}
	var out []endpoint
	for i, raw := range all {
		addr, dev, hasDevice := strings.Cut(raw, "@")
		ap, err := netip.ParseAddrPort(addr)
		if err != nil || ap.Port() == 0 || ap.Addr().Zone() != "" || ap.Addr().Is4In6() || !(ap.Addr().IsLoopback() || ap.Addr().IsPrivate()) {
			return nil, fmt.Errorf("invalid or duplicate private listener %q", raw)
		}
		if i > 0 && (!hasDevice || ap.Addr().IsLoopback()) {
			return nil, fmt.Errorf("additional listener requires private IP:port@interface")
		}
		if hasDevice && (dev == "" || len(dev) > 15 || strings.ContainsAny(dev, "@/: \t\r\n\x00")) {
			return nil, fmt.Errorf("invalid interface %q", dev)
		}
		if seen[ap] == nil {
			seen[ap] = make(map[string]bool)
		}
		if seen[ap][dev] || seen[ap][""] || (dev == "" && len(seen[ap]) > 0) {
			return nil, fmt.Errorf("overlapping listener %q", raw)
		}
		seen[ap][dev] = true
		out = append(out, endpoint{ap.String(), dev})
	}
	return out, nil
}

func (ep endpoint) listen(ctx context.Context) (net.Listener, int, error) {
	var config net.ListenConfig
	index := 0
	if ep.device != "" {
		iface, e := net.InterfaceByName(ep.device)
		if e != nil {
			return nil, 0, e
		}
		index = iface.Index
		if e = bindInterface(&config, ep.device); e != nil {
			return nil, 0, e
		}
	}
	l, e := config.Listen(ctx, "tcp", ep.address)
	return l, index, e
}

// A recreated Linux interface gets a new index. Close only its old listener,
// leaving other listeners and the shared session and MTP gate intact.
func serveEndpoint(ctx context.Context, s *http.Server, ep endpoint) error {
	l, index, e := ep.listen(ctx)
	if e != nil {
		return e
	}
	done := make(chan struct{})
	defer close(done)
	if index != 0 {
		go func() {
			tick := time.NewTicker(15 * time.Second)
			defer tick.Stop()
			for {
				select {
				case <-done:
					return
				case <-ctx.Done():
					return
				case <-tick.C:
					iface, err := net.InterfaceByName(ep.device)
					if err != nil || iface.Index != index {
						l.Close()
						return
					}
				}
			}
		}()
	}
	log.Printf("F50 Manager http://%s interface=%s", ep.address, ep.device)
	return s.Serve(l)
}

func serveExtra(ctx context.Context, s *http.Server, ep endpoint) {
	last := ""
	for ctx.Err() == nil {
		err := serveEndpoint(ctx, s, ep)
		if errors.Is(err, http.ErrServerClosed) || ctx.Err() != nil {
			return
		}
		if err.Error() != last {
			log.Printf("listener %s@%s unavailable, retrying: %v", ep.address, ep.device, err)
			last = err.Error()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}
