package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

type webMetrics struct {
	connections, dnsErrors, connectErrors, unsupported atomic.Uint64
}

// Bind a fresh loopback port per session. The Windows owner check runs on
// each accepted socket before any request is read. Track hijacked streams
// too, since http.Server.Close alone does not stop CONNECT relays.
type webProxy struct {
	stats    webMetrics
	mu       sync.Mutex
	closing  bool
	streams  sync.WaitGroup
	once     sync.Once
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
		p.mu.Lock()
		if p.closing {
			p.mu.Unlock()
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		p.streams.Add(1)
		p.mu.Unlock()
		defer p.streams.Done()
		if r.Method != http.MethodConnect || r.RequestURI != r.Host || r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
			p.stats.unsupported.Add(1)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		timeout, stop := context.WithTimeout(ctx, 10*time.Second)
		defer stop()
		upstream, err := dial(timeout, r.Host)
		if err != nil {
			switch {
			case errors.Is(err, errWebDNS):
				p.stats.dnsErrors.Add(1)
			case errors.Is(err, errWebPort):
				p.stats.unsupported.Add(1)
			default:
				p.stats.connectErrors.Add(1)
			}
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
		p.stats.connections.Add(1)
		finished := make(chan struct{}, 2)
		go func() { io.Copy(upstream, rw.Reader); finished <- struct{}{} }()
		go func() { io.Copy(local, upstream); finished <- struct{}{} }()
		remaining := 2
		select {
		case <-ctx.Done():
		case <-finished:
			remaining--
		}
		local.Close()
		upstream.Close()
		for range remaining {
			<-finished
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
func (p *webProxy) close() {
	p.once.Do(func() {
		p.mu.Lock()
		p.closing = true
		p.mu.Unlock()
		p.cancel()
		p.server.Close()
		p.listener.Close()
		<-p.done
		// A hijacked socket outlives Server.Close. Drain both copy directions
		// before the session owner is allowed to destroy the bridge.
		p.streams.Wait()
	})
}
