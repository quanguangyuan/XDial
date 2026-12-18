package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"sslcon/session"
)

func TestSystemHealth(t *testing.T) {
	s := &session.ConnSession{VPNAddress: "10.3.0.2", DNS: []string{"10.9.0.53", "10.9.0.54"}, MTU: 1399, SplitInclude: []string{"10.9.0.0/16"}}
	p, e := planSystem(s, netip.MustParseAddr("127.0.0.1"), nil)
	if e != nil {
		t.Fatal(e)
	}
	prefix := netip.MustParsePrefix
	if p.checkRoutes(p.routes, []netip.Prefix{prefix("0.0.0.0/0"), prefix("10.8.0.0/16")}) != nil {
		t.Fatal("valid routes")
	}
	for _, conflict := range []string{"10.0.0.0/8", "10.9.5.3/32", "10.3.0.2/32"} {
		if p.checkRoutes(p.routes, []netip.Prefix{prefix(conflict)}) != errSystemOverlap {
			t.Fatal(conflict)
		}
	}
	if p.checkRoutes(nil, nil) != errSystemRouteLost || p.checkRoutes([]netip.Prefix{prefix("0.0.0.0/0")}, nil) != errSystemRouteLost {
		t.Fatal("missing route or default accepted")
	}
	addr := netip.MustParseAddr
	if p.checkDNS([]netip.Addr{addr("::1"), addr("::ffff:10.9.0.53"), p.dns[1]}) != nil {
		t.Fatal("mapped DNS")
	}
	for _, bad := range [][]netip.Addr{nil, p.dns[:1], {p.dns[1], p.dns[0]}, {p.dns[0], p.dns[1], addr("10.9.0.55")}} {
		if p.checkDNS(bad) != errSystemDNSChanged {
			t.Fatal(bad)
		}
	}
}

func TestSystemStopReason(t *testing.T) {
	for _, reason := range []error{errSystemPeer, errSystemDevice, errSystemOverlap, errSystemRouteLost, errSystemDNSChanged, errors.New("sensitive detail")} {
		ctx, cancel := context.WithCancelCause(t.Context())
		s := &session.ConnSession{CloseChan: make(chan struct{})}
		a, b := net.Pipe()
		var count atomic.Int32
		w := forwardSystem(ctx, systemPlan{}, s, a, func() error { count.Add(1); a.Close(); return errors.New("synthetic cleanup failure") })
		switch reason {
		case errSystemPeer:
			close(s.CloseChan)
		case errSystemDevice:
			b.Close()
		default:
			cancel(reason)
		}
		select {
		case <-w.done:
		case <-time.After(time.Second):
			t.Fatal("cleanup stalled")
		}
		cancel(nil)
		w.close()
		w.close()
		b.Close()
		if count.Load() != 1 || !w.cleanupFailed() || w.stopCause() != reason {
			t.Fatal("lost first cause or cleanup", reason, w.stopCause())
		}
		if reason.Error() == "sensitive detail" {
			if w.endedStatus() == reason.Error() {
				t.Fatal("raw error displayed")
			}
		} else if w.endedStatus() != reason.Error() {
			t.Fatal(w.endedStatus())
		}
	}
}
