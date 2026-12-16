package main

import (
	"context"
	"io"
	"sync"
	"sync/atomic"

	"github.com/kafeifei/xdial/core/engine"
	"sslcon/proto"
	"sslcon/session"
	"sslcon/vpn"
)

// The CSTP writer owns the packet after enqueue and prepends its own header.
// Only one consumer reads each direction.
func forwardSystem(ctx context.Context, p systemPlan, s *session.ConnSession, dev io.ReadWriter, cleanup func() error) *webSession {
	ctx, cancel := context.WithCancelCause(ctx)
	var up, down atomic.Uint64
	dns := new(systemDNSStats)
	var failed atomic.Bool
	var wg sync.WaitGroup
	done := make(chan struct{})
	wg.Go(func() {
		defer cancel(errSystemDevice)
		var buf [65535]byte
		for ctx.Err() == nil {
			n, err := dev.Read(buf[:])
			if err != nil {
				return
			}
			if !p.accepts(buf[:n], false) {
				continue
			}
			data := make([]byte, n, n+len(proto.Header))
			copy(data, buf[:n])
			select {
			case s.PayloadOutTLS <- &proto.Payload{Data: data}:
				dns.observe(p, buf[:n], false)
				up.Add(uint64(n))
			case <-ctx.Done():
				return
			case <-s.CloseChan:
				cancel(errSystemPeer)
				return
			}
		}
	})
	wg.Go(func() {
		defer cancel(errSystemDevice)
		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
				return
			case <-s.CloseChan:
				cancel(errSystemPeer)
				return
			case pl, ok := <-s.PayloadIn:
				if !ok || pl == nil {
					cancel(errSystemPeer)
					return
				}
				if pl.Type != 0 || !p.accepts(pl.Data, true) {
					vpn.ReleasePayloadBuffer(pl)
					continue
				}
				size := len(pl.Data)
				n, err := dev.Write(pl.Data)
				if err == nil && n == size {
					dns.observe(p, pl.Data, true)
				}
				vpn.ReleasePayloadBuffer(pl)
				if err != nil || (n != 0 && n != size) {
					return
				}
				down.Add(uint64(n))
			}
		}
	})
	go func() {
		<-ctx.Done()
		// Adapter Close releases a blocking read. Cleanup also verifies removal.
		if cleanup() != nil {
			failed.Store(true)
		}
		wg.Wait()
		close(done)
	}()
	return &webSession{
		systemDNS: dns, systemRoutes: len(p.routes), route: webRoute{servers: p.dns},
		done: done, cleanupFailed: failed.Load, stopCause: func() error { return context.Cause(ctx) },
		close: func() { cancel(nil); <-done },
		stats: func() engine.VPNBridgeStats { return engine.VPNBridgeStats{UpBytes: up.Load(), DownBytes: down.Load()} },
	}
}
