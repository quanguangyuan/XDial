//go:build with_gvisor

package main

import (
	"sync"

	"github.com/sagernet/gvisor/pkg/buffer"
	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/header"
	"github.com/sagernet/gvisor/pkg/tcpip/stack"
	tun "github.com/sagernet/sing-tun"
)

// The packet engine runs a gVisor stack. A service lease carries frames over
// the pipe instead of a local Wintun ring, so it supplies its own link
// endpoint. Frames are dispatched by IP version, as on the native device.
var _ tun.GVisorTun = (*leaseDevice)(nil)

func (d *leaseDevice) UpdateRouteOptions(tun.Options) error { return errLease }

func (d *leaseDevice) NewEndpoint() (stack.LinkEndpoint, stack.NICOptions, error) {
	return &leaseEndpoint{dev: d}, stack.NICOptions{}, nil
}

func (d *leaseDevice) WritePacket(pkt *stack.PacketBuffer) (int, error) {
	return d.Write(flatten(pkt.AsSlices()))
}

func flatten(parts [][]byte) []byte {
	if len(parts) == 1 {
		return parts[0]
	}
	var b []byte
	for _, p := range parts {
		b = append(b, p...)
	}
	return b
}

type leaseEndpoint struct {
	dev        *leaseDevice
	access     sync.RWMutex
	dispatcher stack.NetworkDispatcher
}

var _ stack.LinkEndpoint = (*leaseEndpoint)(nil)

func (e *leaseEndpoint) MTU() uint32                             { return uint32(e.dev.mtu) }
func (e *leaseEndpoint) SetMTU(uint32)                           {}
func (e *leaseEndpoint) MaxHeaderLength() uint16                 { return 0 }
func (e *leaseEndpoint) LinkAddress() tcpip.LinkAddress          { return "" }
func (e *leaseEndpoint) SetLinkAddress(tcpip.LinkAddress)        {}
func (e *leaseEndpoint) Wait()                                   {}
func (e *leaseEndpoint) ARPHardwareType() header.ARPHardwareType { return header.ARPHardwareNone }
func (e *leaseEndpoint) AddHeader(*stack.PacketBuffer)           {}
func (e *leaseEndpoint) ParseHeader(*stack.PacketBuffer) bool    { return true }
func (e *leaseEndpoint) Close()                                  {}
func (e *leaseEndpoint) SetOnCloseAction(func())                 {}
func (e *leaseEndpoint) Capabilities() stack.LinkEndpointCapabilities {
	return stack.CapabilityRXChecksumOffload
}

func (e *leaseEndpoint) Attach(dispatcher stack.NetworkDispatcher) {
	e.access.Lock()
	defer e.access.Unlock()
	if dispatcher == nil {
		e.dispatcher = nil
		return
	}
	if e.dispatcher == nil {
		e.dispatcher = dispatcher
		go e.dispatchLoop()
	}
}

func (e *leaseEndpoint) IsAttached() bool {
	e.access.RLock()
	defer e.access.RUnlock()
	return e.dispatcher != nil
}

func (e *leaseEndpoint) dispatchLoop() {
	for {
		b, release, err := e.dev.ReadPacket()
		if err != nil {
			return
		}
		var protocol tcpip.NetworkProtocolNumber
		switch {
		case len(b) > 0 && header.IPVersion(b) == header.IPv4Version:
			protocol = header.IPv4ProtocolNumber
		case len(b) > 0 && header.IPVersion(b) == header.IPv6Version:
			protocol = header.IPv6ProtocolNumber
		default:
			release()
			continue
		}
		pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(b), IsForwardedPacket: true})
		release()
		e.access.RLock()
		dispatcher := e.dispatcher
		e.access.RUnlock()
		if dispatcher == nil {
			pkt.DecRef()
			return
		}
		dispatcher.DeliverNetworkPacket(protocol, pkt)
		pkt.DecRef()
	}
}

func (e *leaseEndpoint) WritePackets(list stack.PacketBufferList) (int, tcpip.Error) {
	n := 0
	for _, pkt := range list.AsSlice() {
		if _, err := e.dev.Write(flatten(pkt.AsSlices())); err != nil {
			return n, &tcpip.ErrAborted{}
		}
		n++
	}
	return n, nil
}
