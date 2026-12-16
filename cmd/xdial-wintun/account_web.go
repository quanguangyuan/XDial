package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// Only the assigned VPN bridge may resolve and dial browser destinations.
// Nothing here changes machine DNS or falls back to a host socket.
type webBridge interface {
	DialTCP(context.Context, string) (net.Conn, error)
	DialUDP(*net.UDPAddr, *net.UDPAddr) (net.Conn, error)
}

type webRoute struct {
	bridge  webBridge
	servers []netip.Addr
}

var errWebRoute = errors.New("VPN web destination unavailable")

func (r webRoute) lookup(ctx context.Context, host string) (netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if !ip.Is4() || !ip.IsGlobalUnicast() {
			return netip.Addr{}, errWebRoute
		}
		return ip, nil
	}
	q := new(dns.Msg).SetQuestion(dns.Fqdn(host), dns.TypeA)
	for _, server := range r.servers {
		if ctx.Err() != nil {
			break
		}
		for _, network := range []string{"udp", "tcp"} {
			var conn net.Conn
			var err error
			if network == "udp" {
				conn, err = r.bridge.DialUDP(nil, &net.UDPAddr{IP: server.AsSlice(), Port: 53})
			} else {
				conn, err = r.bridge.DialTCP(ctx, net.JoinHostPort(server.String(), "53"))
			}
			if err != nil {
				break
			}
			client := dns.Client{Net: network, Timeout: 3 * time.Second}
			answer, _, err := client.ExchangeWithConnContext(ctx, q, &dns.Conn{Conn: conn})
			conn.Close()
			if err != nil || !answer.Response || answer.Id != q.Id || len(answer.Question) != 1 || !strings.EqualFold(answer.Question[0].Name, q.Question[0].Name) || answer.Question[0].Qtype != dns.TypeA {
				break
			}
			if answer.Truncated {
				continue
			}
			if answer.Rcode == dns.RcodeNameError {
				return netip.Addr{}, errWebRoute
			}
			if answer.Rcode != dns.RcodeSuccess {
				break
			}
			name := q.Question[0].Name
			for range 10 {
				next := ""
				for _, rr := range answer.Answer {
					if !strings.EqualFold(rr.Header().Name, name) || rr.Header().Class != dns.ClassINET {
						continue
					}
					switch rec := rr.(type) {
					case *dns.CNAME:
						next = rec.Target
					case *dns.A:
						if ip, ok := netip.AddrFromSlice(rec.A.To4()); ok && ip.IsGlobalUnicast() {
							return ip, nil
						}
					}
				}
				if next == "" {
					break
				}
				name = next
			}
			break
		}
	}
	return netip.Addr{}, errWebRoute
}

func (r webRoute) dial(ctx context.Context, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || !validVPNServer(addr) || (port != "443" && port != "8443") {
		return nil, errWebRoute
	}
	ip, err := r.lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	return r.bridge.DialTCP(ctx, net.JoinHostPort(ip.String(), port))
}

// Bind a fresh loopback port per session. The Windows owner check runs on
// each accepted socket before any request is read. Track hijacked streams
// too, since http.Server.Close alone does not stop CONNECT relays.
type webProxy struct {
	listener net.Listener
	server   *http.Server
	cancel   context.CancelFunc
	done     chan struct{}
}

func startWebProxy(accept func(net.Conn) bool, dial func(context.Context, string) (net.Conn, error)) (*webProxy, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &webProxy{listener: ln, cancel: cancel, done: make(chan struct{})}
	p.server = &http.Server{ReadHeaderTimeout: 5 * time.Second, MaxHeaderBytes: 8192, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.RequestURI != r.Host || r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		timeout, stop := context.WithTimeout(ctx, 10*time.Second)
		defer stop()
		upstream, err := dial(timeout, r.Host)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer upstream.Close()
		local, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer local.Close()
		if _, err = io.WriteString(local, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			return
		}
		finished := make(chan struct{}, 2)
		go func() { io.Copy(upstream, rw.Reader); finished <- struct{}{} }()
		go func() { io.Copy(local, upstream); finished <- struct{}{} }()
		select {
		case <-ctx.Done():
		case <-finished:
		}
	})}
	p.server.SetKeepAlivesEnabled(false)
	go func() { defer close(p.done); defer cancel(); p.server.Serve(ownedListener{ln, accept}) }()
	return p, nil
}

type ownedListener struct {
	net.Listener
	allowed func(net.Conn) bool
}

func (l ownedListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if l.allowed(c) {
			return c, nil
		}
		c.Close()
	}
}
func (p *webProxy) close() { p.cancel(); p.server.Close(); p.listener.Close(); <-p.done }
