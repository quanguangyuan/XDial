package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miekg/dns"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
)

// The DNS and TCP servers live entirely inside the synthetic CSTP gateway.
func browserPeer(t *testing.T, cert tls.Certificate, ip [4]byte) *channel.Endpoint {
	s := stack.New(stack.Options{NetworkProtocols: []stack.NetworkProtocolFactory{ipv4.NewProtocol}, TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol}})
	t.Cleanup(s.Destroy)
	ep := channel.New(128, 1399, "")
	addr := tcpip.AddrFrom4(ip)
	if err := s.CreateNIC(1, ep); err != nil {
		t.Fatal(err)
	}
	if err := s.AddProtocolAddress(1, tcpip.ProtocolAddress{Protocol: ipv4.ProtocolNumber, AddressWithPrefix: addr.WithPrefix()}, stack.AddressProperties{}); err != nil {
		t.Fatal(err)
	}
	s.AddRoute(tcpip.Route{Destination: header.IPv4EmptySubnet, NIC: 1})
	u, err := gonet.DialUDP(s, &tcpip.FullAddress{NIC: 1, Addr: addr, Port: 53}, nil, ipv4.ProtocolNumber)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { u.Close() })
	go func() {
		var b [2048]byte
		for {
			n, from, err := u.ReadFrom(b[:])
			if err != nil {
				return
			}
			var q dns.Msg
			if q.Unpack(b[:n]) != nil || len(q.Question) != 1 {
				continue
			}
			name := q.Question[0].Name
			a := new(dns.Msg).SetReply(&q)
			switch strings.ToLower(name) {
			case "missing.xdial.test.":
				a.Rcode = dns.RcodeNameError
			case "failure.xdial.test.":
				a.Rcode = dns.RcodeServerFailure
			case "refused.xdial.test.":
				a.Rcode = dns.RcodeRefused
			case "truncated.xdial.test.":
				a.Truncated = true
			case "app.example.com.", "target.example.com.", "resolver.xdial.test.", "browser.xdial.test.":
				if q.Question[0].Qtype != dns.TypeA {
					// Empty AAAA or HTTPS answer. The lab endpoint is IPv4 only.
				} else if strings.EqualFold(name, "app.example.com.") {
					a.Answer = []dns.RR{&dns.CNAME{Hdr: dns.RR_Header{Name: name, Rrtype: dns.TypeCNAME, Class: dns.ClassINET}, Target: "target.example.com."}}
				} else {
					a.Answer = []dns.RR{&dns.A{Hdr: dns.RR_Header{Name: name, Rrtype: dns.TypeA, Class: dns.ClassINET}, A: net.IP(ip[:])}}
				}
			default:
				continue
			}
			data, _ := a.Pack()
			u.WriteTo(data, from)
		}
	}()
	if ip[0] == 10 {
		web, e := gonet.ListenTCP(s, tcpip.FullAddress{NIC: 1, Addr: addr, Port: 8080}, ipv4.ProtocolNumber)
		if e != nil {
			t.Fatal(e)
		}
		server := &http.Server{ReadHeaderTimeout: 3 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.Host != "browser.xdial.test:8080" || r.URL.Path != "/page" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, "<!doctype html><p>xdial-system-page-loaded</p>")
		})}
		go server.Serve(web)
		t.Cleanup(func() { server.Close(); web.Close() })
	}
	ln, err := gonet.ListenTCP(s, tcpip.FullAddress{NIC: 1, Addr: addr, Port: 443}, ipv4.ProtocolNumber)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err == nil {
			defer c.Close()
			server := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{cert}})
			req, err := http.ReadRequest(bufio.NewReader(server))
			if err != nil || req.Host != "app.example.com" || req.URL.Path != "/probe" {
				return
			}
			io.WriteString(server, "HTTP/1.1 200 OK\r\nContent-Length: 5\r\n\r\nhello")
			io.Copy(io.Discard, server)
		}
	}()
	return ep
}
func serveBrowserPeer(ep *channel.Endpoint, rw *bufio.ReadWriter) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	send := func(kind byte, data []byte) error {
		mu.Lock()
		defer mu.Unlock()
		h := [8]byte{'S', 'T', 'F', 1, 0, 0, kind, 0}
		binary.BigEndian.PutUint16(h[4:], uint16(len(data)))
		rw.Write(h[:])
		rw.Write(data)
		return rw.Flush()
	}
	go func() {
		for {
			pkt := ep.ReadContext(ctx)
			if pkt == nil {
				return
			}
			v := pkt.ToView()
			pkt.DecRef()
			err := send(0, v.AsSlice())
			v.Release()
			if err != nil {
				return
			}
		}
	}()
	var h [8]byte
	for {
		if _, err := io.ReadFull(rw, h[:]); err != nil {
			return
		}
		b := make([]byte, binary.BigEndian.Uint16(h[4:]))
		if _, err := io.ReadFull(rw, b); err != nil {
			return
		}
		if h[6] == 3 && send(4, nil) != nil {
			return
		}
		if h[6] != 0 {
			continue
		}
		pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(b)})
		ep.InjectInbound(ipv4.ProtocolNumber, pkt)
		pkt.DecRef()
	}
}
func TestAccountBrowserTunnel(t *testing.T) {
	if os.Getenv("XDIAL_WEB_CHILD") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestAccountBrowserTunnel$", "-test.timeout=25s")
		cmd.Env = append(os.Environ(), "XDIAL_WEB_CHILD=1", "GODEBUG=x509usefallbackroots=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	srv, roots, calls := accountLabServer(t, [4]byte{192, 0, 2, 53}, "192.0.2.2", "")
	out := connectAccount(t.Context(), srv.Listener.Addr().String(), "synthetic", "test-password")
	if out.session == nil {
		t.Fatal(out.status, calls.Load())
	}
	defer out.session.close()
	p, err := startWebProxy(func(net.Conn) bool { return true }, out.session.route.dial)
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	c, err := net.DialTimeout("tcp4", p.listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(12 * time.Second))
	io.WriteString(c, "CONNECT app.example.com:443 HTTP/1.1\r\nHost: app.example.com:443\r\n\r\n")
	reader := bufio.NewReader(c)
	res, err := http.ReadResponse(reader, &http.Request{Method: "CONNECT"})
	if err != nil || res.StatusCode != 200 {
		t.Fatal(err, res)
	}
	client := tls.Client(c, &tls.Config{RootCAs: roots, ServerName: "app.example.com"})
	if err := client.Handshake(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(client, "GET /probe HTTP/1.1\r\nHost: app.example.com\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	page, err := http.ReadResponse(bufio.NewReader(client), &http.Request{Method: "GET"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(page.Body)
	page.Body.Close()
	stats := out.session.stats()
	if err != nil || page.StatusCode != 200 || string(data) != "hello" || calls.Load() != 3 || p.stats.connections.Load() != 1 || stats.DownBytes == 0 || stats.UpBytes == 0 {
		t.Fatal("missing HTTPS response or incorrect tunnel counters", err)
	}
	p.close()
	out.session.close()
	select {
	case <-out.session.done:
	default:
		t.Fatal("session open")
	}
	if _, err := client.Read(make([]byte, 1)); err == nil || os.IsTimeout(err) {
		t.Fatal("proxy leaked")
	}
}
func accountLabServer(t *testing.T, ip [4]byte, client, extra string) (*httptest.Server, *x509.CertPool, *atomic.Int32) {
	return accountLabServerObserved(t, ip, client, extra, nil)
}

func accountLabServerObserved(t *testing.T, ip [4]byte, client, extra string, connected chan<- net.Conn) (*httptest.Server, *x509.CertPool, *atomic.Int32) {
	peer := make(chan *channel.Endpoint, 1)
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			io.WriteString(w, "<config-auth type=\"auth-request\"><auth><form action=\"/auth\"><input name=\"username\" type=\"text\"/><input name=\"password\" type=\"password\"/></form></auth></config-auth>")
		case 2:
			http.SetCookie(w, &http.Cookie{Name: "webvpn", Value: "synthetic", Secure: true})
			io.WriteString(w, "<config-auth type=\"complete\"/>")
		case 3:
			if r.Method != "CONNECT" || r.Header.Get("Cookie") != "webvpn=synthetic" {
				w.WriteHeader(403)
				return
			}
			c, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			defer c.Close()
			c.SetDeadline(time.Now().Add(55 * time.Second))
			io.WriteString(rw, "HTTP/1.1 200 OK\r\nX-CSTP-Address: "+client+"\r\nX-CSTP-Netmask: 255.255.255.0\r\nX-CSTP-DNS: "+net.IP(ip[:]).String()+"\r\nX-CSTP-MTU: 1399\r\n"+extra+"\r\n")
			rw.Flush()
			if connected != nil {
				connected <- c
			}
			serveBrowserPeer(<-peer, rw)
		default:
			w.WriteHeader(403)
		}
	}))
	t.Cleanup(srv.Close)
	peer <- browserPeer(t, srv.TLS.Certificates[0], ip)
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	x509.SetFallbackRoots(roots)
	return srv, roots, &calls
}

func TestAccountWebLimits(t *testing.T) {
	for _, addr := range []string{"app.example.test:80", "app.example.com:443", "local:22", "app.example.test:0", "bad/path:443"} {
		if _, err := (webRoute{}).dial(t.Context(), addr); err == nil {
			t.Fatal(addr)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := connectAccount(ctx, "gateway.invalid", "test", "synthetic"); r.session != nil {
		t.Fatal("cancelled")
	}
}
