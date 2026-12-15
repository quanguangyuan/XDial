//go:build windows && with_gvisor

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"golang.org/x/sys/windows"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
)

// The echo peer has no host sockets. Its only link is the mock CSTP stream.
func labStreamPeer(t *testing.T, dst netip.Addr, payload []byte) *channel.Endpoint {
	t.Helper()
	s := stack.New(stack.Options{NetworkProtocols: []stack.NetworkProtocolFactory{ipv4.NewProtocol}, TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol}})
	t.Cleanup(s.Destroy)
	ep := channel.New(128, 1399, "")
	addr := tcpip.AddrFrom4(dst.As4())
	if err := s.CreateNIC(1, ep); err != nil {
		t.Fatal(err)
	}
	if err := s.AddProtocolAddress(1, tcpip.ProtocolAddress{Protocol: ipv4.ProtocolNumber, AddressWithPrefix: addr.WithPrefix()}, stack.AddressProperties{}); err != nil {
		t.Fatal(err)
	}
	s.AddRoute(tcpip.Route{Destination: header.IPv4EmptySubnet, NIC: 1})
	ln, err := gonet.ListenTCP(s, tcpip.FullAddress{NIC: 1, Addr: addr, Port: 12345}, ipv4.ProtocolNumber)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() { ln.Close(); <-done })
	go func() {
		defer close(done)
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		if err = c.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
			t.Error(err)
			return
		}
		b := make([]byte, len(payload))
		if _, err = io.ReadFull(c, b); err != nil || !bytes.Equal(b, payload) {
			t.Error("unexpected TCP payload", err)
			return
		}
		if _, err = c.Write(b); err != nil {
			t.Error(err)
		}
	}()
	return ep
}

func injectStream(ep *channel.Endpoint, b []byte) {
	pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(b)})
	ep.InjectInbound(ipv4.ProtocolNumber, pkt)
	pkt.DecRef()
}

func pumpStream(ep *channel.Endpoint, send func(byte, []byte) error) func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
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
	return func() { cancel(); <-done }
}

func checkStream(t *testing.T, target netip.Prefix, name string, blocked bool, parts [][]byte, incomplete bool) {
	t.Helper()
	if !ownsRoute(name, target) {
		t.Fatal("capture route missing before TCP dial")
	}
	d := net.Dialer{Timeout: 5 * time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP("198.18.0.1")}}
	c, err := d.DialContext(t.Context(), "tcp4", netip.AddrPortFrom(target.Addr(), 12345).String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err = c.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	for index, part := range parts {
		if index > 0 {
			time.Sleep(40 * time.Millisecond)
		}
		if n, e := c.Write(part); e != nil || n != len(part) {
			t.Fatal("incomplete TCP write", n, e)
		}
	}
	payload := bytes.Join(parts, nil)
	b := make([]byte, len(payload))
	n, err := io.ReadFull(c, b)
	if blocked {
		if incomplete {
			elapsed := time.Since(started)
			// Allow for the sniffer starting just before the local client writes.
			if elapsed < C.ReadPayloadTimeout/2 {
				t.Fatal("TCP closed before waiting for the missing fragment", elapsed)
			}
			t.Log("incomplete stream closed after", elapsed)
		}
		if n != 0 || (!errors.Is(err, io.EOF) && !errors.Is(err, windows.WSAECONNRESET)) {
			t.Fatal("expected explicit TCP closure", n, err)
		}
	} else if err != nil || !bytes.Equal(b, payload) {
		t.Fatal("missing TCP echo", err)
	}
	if !ownsRoute(name, target) {
		t.Fatal("capture route lost after TCP test")
	}
}
