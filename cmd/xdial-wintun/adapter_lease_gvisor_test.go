//go:build with_gvisor

package main

import (
	"net"
	"testing"
	"time"

	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/stack"
)

type recordDispatcher chan tcpip.NetworkProtocolNumber

func (r recordDispatcher) DeliverNetworkPacket(p tcpip.NetworkProtocolNumber, _ *stack.PacketBuffer) {
	r <- p
}
func (r recordDispatcher) DeliverLinkPacket(tcpip.NetworkProtocolNumber, *stack.PacketBuffer) {}

// The service lease must feed the gVisor packet engine, IPv4 and IPv6 alike.
func TestLeaseEndpointDispatchesBothFamilies(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	d := newLeaseDevice(a, "XDial-test", 1400)
	ep, _, err := d.NewEndpoint()
	if err != nil {
		t.Fatal(err)
	}
	got := make(recordDispatcher, 4)
	ep.Attach(got)
	v4 := make([]byte, 20)
	v4[0] = 0x45
	d.packets <- v4
	d.packets <- v6Packet(v6Local.String(), "2001:db8::1", 8)
	d.packets <- []byte{0x10, 0, 0, 0}
	for _, want := range []tcpip.NetworkProtocolNumber{0x0800, 0x86dd} {
		select {
		case p := <-got:
			if p != want {
				t.Fatal("protocol", p, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("frame not dispatched")
		}
	}
	close(d.packets)
	select {
	case p := <-got:
		t.Fatal("unknown version dispatched", p)
	case <-time.After(100 * time.Millisecond):
	}
}
