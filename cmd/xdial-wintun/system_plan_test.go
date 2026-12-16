package main

import (
	"encoding/binary"
	"net"
	"net/netip"
	"testing"
	"time"

	"sslcon/proto"
	"sslcon/session"
)

func TestSystemSplit(t *testing.T) {
	s := &session.ConnSession{VPNAddress: "10.2.0.5", MTU: 1399, SplitInclude: []string{"10.0.0.0/255.0.0.0", "192.168.1.0/24", "203.0.113.0/24"}, SplitExclude: []string{"10.1.0.0/16"}, DNS: []string{"10.1.0.2", "10.2.0.53", "10.2.0.53", "192.168.1.1"}}
	gateway := netip.MustParseAddr("10.3.0.1")
	existing := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("192.168.1.0/25"), netip.MustParsePrefix("10.4.0.1/32")}
	p, err := planSystem(s, gateway, existing)
	if err != nil || len(p.dns) != 1 || p.dns[0].String() != "10.2.0.53" {
		t.Fatal(err, p.dns)
	}
	for _, a := range []string{"10.2.0.5", "10.3.0.1", "10.1.0.2", "192.168.1.1", "10.4.0.1", "203.0.113.1", "172.16.0.1", "127.0.0.1"} {
		if p.allowed.Contains(netip.MustParseAddr(a)) {
			t.Fatal(a)
		}
	}
	for _, a := range []string{"10.2.0.53", "192.168.1.190", "10.4.0.2"} {
		if !p.allowed.Contains(netip.MustParseAddr(a)) {
			t.Fatal(a)
		}
	}
	for _, bad := range []string{"", "10.0.0.1/255.0.255.0", "::/0", "0.0.0.0/0"} {
		s.SplitExclude = []string{bad}
		if _, err := planSystem(s, gateway, existing); err == nil {
			t.Fatal(bad)
		}
	}
	s.SplitInclude = nil
	s.SplitExclude = nil
	p, err = planSystem(s, gateway, existing)
	if err != nil || p.allowed.Contains(netip.MustParseAddr("8.8.8.8")) || !p.allowed.Contains(netip.MustParseAddr("172.16.0.1")) {
		t.Fatal("unsafe fallback")
	}
	for _, change := range []func(*session.ConnSession){func(c *session.ConnSession) { c.DNS = nil }, func(c *session.ConnSession) { c.SplitInclude = []string{""} }, func(c *session.ConnSession) { c.DynamicSplitTunneling = true }, func(c *session.ConnSession) { c.VPNAddress = "192.168.1.20" }, func(c *session.ConnSession) { c.MTU = 65536 }} {
		c := &session.ConnSession{VPNAddress: s.VPNAddress, MTU: s.MTU, DNS: s.DNS}
		change(c)
		if _, e := planSystem(c, gateway, existing); e == nil {
			t.Fatal("unsafe input accepted")
		}
	}
}

func TestSystemPackets(t *testing.T) {
	s := &session.ConnSession{VPNAddress: "10.10.0.2", MTU: 1399, DNS: []string{"10.10.0.3"}, PayloadIn: make(chan *proto.Payload, 4), PayloadOutTLS: make(chan *proto.Payload, 3), CloseChan: make(chan struct{})}
	p, err := planSystem(s, netip.MustParseAddr("127.0.0.1"), nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b := net.Pipe()
	defer b.Close()
	b.SetDeadline(time.Now().Add(2 * time.Second))
	w := forwardSystem(t.Context(), p, s, a, a.Close)
	defer w.close()
	packet := func(src, dst string) []byte {
		v := make([]byte, 28)
		v[0] = 0x45
		binary.BigEndian.PutUint16(v[2:], 28)
		copy(v[12:], netip.MustParseAddr(src).AsSlice())
		copy(v[16:], netip.MustParseAddr(dst).AsSlice())
		return v
	}
	for _, data := range [][]byte{{0x45}, packet(s.VPNAddress, "203.0.113.1"), packet(s.VPNAddress, s.DNS[0])} {
		if _, err := b.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case pl := <-s.PayloadOutTLS:
		if !p.accepts(pl.Data, false) || cap(pl.Data) < len(pl.Data)+8 {
			t.Fatal("invalid upload")
		}
	case <-time.After(time.Second):
		t.Fatal("upload stalled")
	}
	s.PayloadIn <- &proto.Payload{Data: packet(s.DNS[0], "10.10.0.7")}
	s.PayloadIn <- &proto.Payload{Data: packet(s.DNS[0], s.VPNAddress)}
	var buf [100]byte
	if n, e := b.Read(buf[:]); e != nil || !p.accepts(buf[:n], true) {
		t.Fatal("invalid download", e)
	}
	close(s.CloseChan)
	select {
	case <-w.done:
	case <-time.After(time.Second):
		t.Fatal("peer close stalled")
	}
	if w.cleanupFailed() || w.stats().UpBytes != 28 || w.stats().DownBytes != 28 {
		t.Fatal("unexpected packet counts or cleanup")
	}
}
