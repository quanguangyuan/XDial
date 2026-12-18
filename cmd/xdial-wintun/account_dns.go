package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// Only the VPN bridge resolves and dials browser destinations. The host
// resolver and host TCP stack are never fallbacks for a website.
type webBridge interface {
	DialTCP(context.Context, string) (net.Conn, error)
	DialUDP(*net.UDPAddr, *net.UDPAddr) (net.Conn, error)
}
type webRoute struct {
	bridge  webBridge
	servers []netip.Addr
}

var (
	errWebRoute = errors.New("VPN web destination unavailable")
	errWebDNS   = errors.New("VPN DNS unavailable")
	errWebPort  = errors.New("unsupported VPN web destination")
)

func (r webRoute) exchange(ctx context.Context, server netip.Addr, q *dns.Msg, tcp bool) (*dns.Msg, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var conn net.Conn
	var err error
	client := dns.Client{Net: "udp", Timeout: 3 * time.Second}
	if tcp {
		client.Net = "tcp"
		conn, err = r.bridge.DialTCP(ctx, net.JoinHostPort(server.String(), "53"))
	} else {
		conn, err = r.bridge.DialUDP(nil, &net.UDPAddr{IP: server.AsSlice(), Port: 53})
	}
	if err != nil {
		return nil, errWebDNS
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	answer, _, err := client.ExchangeWithConnContext(ctx, q, &dns.Conn{Conn: conn})
	if err != nil || !answer.Response || answer.Opcode != q.Opcode || answer.Id != q.Id || len(answer.Question) != 1 || !strings.EqualFold(answer.Question[0].Name, q.Question[0].Name) || answer.Question[0].Qtype != dns.TypeA || answer.Question[0].Qclass != dns.ClassINET {
		return nil, errWebDNS
	}
	return answer, nil
}

func (r webRoute) query(ctx context.Context, name string) (*dns.Msg, error) {
	q := new(dns.Msg).SetQuestion(name, dns.TypeA)
	for _, server := range r.servers {
		if ctx.Err() != nil {
			break
		}
		answer, err := r.exchange(ctx, server, q, false)
		if err == nil && answer.Truncated {
			answer, err = r.exchange(ctx, server, q, true)
		}
		if err != nil || answer.Truncated {
			continue
		}
		switch answer.Rcode {
		case dns.RcodeNameError:
			return nil, errWebDNS
		case dns.RcodeSuccess:
			return answer, nil
		}
	}
	return nil, errWebDNS
}

// Accept only A records on the answer's alias chain. Some gateways send
// the alias alone, requiring a second DNS question inside the same tunnel.
func (r webRoute) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if !ip.Is4() || !ip.IsGlobalUnicast() {
			return nil, errWebPort
		}
		return []netip.Addr{ip}, nil
	}
	name := strings.ToLower(dns.Fqdn(host))
	seen := make(map[string]bool)
	var answer *dns.Msg
	for len(seen) < 10 && !seen[name] {
		seen[name] = true
		if answer == nil {
			var err error
			answer, err = r.query(ctx, name)
			if err != nil {
				return nil, err
			}
		}
		var ips []netip.Addr
		next := ""
		for _, rr := range answer.Answer {
			if !strings.EqualFold(rr.Header().Name, name) || rr.Header().Class != dns.ClassINET {
				continue
			}
			switch rec := rr.(type) {
			case *dns.CNAME:
				next = strings.ToLower(rec.Target)
			case *dns.A:
				if ip, ok := netip.AddrFromSlice(rec.A.To4()); ok && ip.IsGlobalUnicast() && !slices.Contains(ips, ip) {
					ips = append(ips, ip)
				}
			}
		}
		if len(ips) > 0 {
			return ips, nil
		}
		if next != "" {
			if !validVPNServer(strings.TrimSuffix(next, ".")) || strings.Contains(next, ":") {
				break
			}
			name = next
			continue
		}
		if strings.EqualFold(name, answer.Question[0].Name) {
			break
		}
		var err error
		answer, err = r.query(ctx, name)
		if err != nil {
			return nil, err
		}
		delete(seen, name) // process the newly received answer for this same name
	}
	return nil, errWebDNS
}

func (r webRoute) dial(ctx context.Context, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || !validVPNServer(addr) || (port != "443" && port != "8443") {
		return nil, errWebPort
	}
	ips, err := r.lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	// Try distinct endpoints before forwarding any browser bytes. Never replay
	// an application request or create another VPN session.
	for i, ip := range ips {
		if ctx.Err() != nil {
			break
		}
		attempt := ctx
		cancel := func() {}
		if i+1 < len(ips) {
			attempt, cancel = context.WithTimeout(ctx, 2500*time.Millisecond)
		}
		conn, err := r.bridge.DialTCP(attempt, net.JoinHostPort(ip.String(), port))
		cancel()
		if err == nil {
			return conn, nil
		}
	}
	return nil, errWebRoute
}
