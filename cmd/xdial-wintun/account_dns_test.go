package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/miekg/dns"
)

// Both ends of each DNS exchange are in memory. The fake bridge chooses
// the response by transport and records only numeric test endpoints.
type browserDNSFixture struct {
	calls []string
	mode  string
}

func (f *browserDNSFixture) reply(tcp bool) net.Conn {
	client, peer := net.Pipe()
	go func() {
		defer peer.Close()
		server := dns.Conn{Conn: peer}
		q, err := server.ReadMsg()
		if err != nil {
			return
		}
		a := new(dns.Msg).SetReply(q)
		switch f.mode {
		case "mismatch":
			a.Question[0].Name = "wrong.invalid."
		case "loop":
			a.Answer = []dns.RR{&dns.CNAME{Hdr: dns.RR_Header{Name: q.Question[0].Name, Rrtype: dns.TypeCNAME, Class: dns.ClassINET}, Target: q.Question[0].Name}}
		case "blocked":
			var buf [1]byte
			peer.Read(buf[:])
			return
		default:
			if !tcp {
				a.Truncated = true
			} else {
				for _, last := range []byte{3, 3, 4} {
					a.Answer = append(a.Answer, &dns.A{Hdr: dns.RR_Header{Name: q.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET}, A: net.IPv4(192, 0, 2, last)})
				}
			}
		}
		server.WriteMsg(a)
	}()
	return client
}
func (f *browserDNSFixture) DialUDP(_ *net.UDPAddr, dst *net.UDPAddr) (net.Conn, error) {
	f.calls = append(f.calls, "udp "+dst.String())
	return f.reply(false), nil
}
func (f *browserDNSFixture) DialTCP(_ context.Context, dst string) (net.Conn, error) {
	f.calls = append(f.calls, "tcp "+dst)
	switch dst {
	case "192.0.2.53:53":
		return f.reply(true), nil
	case "192.0.2.4:443":
		a, b := net.Pipe()
		b.Close()
		return a, nil
	default:
		return nil, errWebRoute
	}
}
func TestAccountDNSFallback(t *testing.T) {
	f := &browserDNSFixture{}
	route := webRoute{bridge: f, servers: []netip.Addr{netip.MustParseAddr("192.0.2.53")}}
	conn, err := route.dial(t.Context(), "app.example.test:443")
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if !slices.Equal(f.calls, []string{"udp 192.0.2.53:53", "tcp 192.0.2.53:53", "tcp 192.0.2.3:443", "tcp 192.0.2.4:443"}) {
		t.Fatal(f.calls)
	}
	for _, mode := range []string{"mismatch", "loop", "blocked"} {
		f.mode = mode
		f.calls = nil
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		_, err := route.dial(ctx, "app.example.test:443")
		cancel()
		if !errors.Is(err, errWebDNS) || len(f.calls) != 1 {
			t.Fatal(mode, err, f.calls)
		}
	}
}
