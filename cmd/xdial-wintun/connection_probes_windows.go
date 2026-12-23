package main

import (
	"context"
	"strconv"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Session-local fixed mailboxes. Auto-reset events transfer ownership of
// each slot between the tray thread and one worker goroutine. The random
// dial ID and the reviewed gateway digest bind these objects to one dial.
const probeSlotSize = unsafe.Sizeof(probeRequest{}) + unsafe.Sizeof(probeReply{})

type probeChannel struct {
	mapping windows.Handle
	view    uintptr
	slots   [latencyParallel]probeSlot
}
type probeSlot struct {
	view           uintptr
	request, reply windows.Handle
}

func (p *probeChannel) close() {
	if p == nil {
		return
	}
	for _, s := range p.slots {
		if s.request != 0 {
			windows.CloseHandle(s.request)
		}
		if s.reply != 0 {
			windows.CloseHandle(s.reply)
		}
	}
	if p.view != 0 {
		windows.UnmapViewOfFile(p.view)
	}
	if p.mapping != 0 {
		windows.CloseHandle(p.mapping)
	}
}

func openProbeChannel(key string, create bool) (*probeChannel, error) {
	const size = probeSlotSize * latencyParallel
	name := eventKey(key, "probes")
	var h windows.Handle
	var err error
	if create {
		h, err = windows.CreateFileMapping(windows.InvalidHandle, nil, windows.PAGE_READWRITE, 0, uint32(size), name)
	} else {
		v, _, _ := openGatewayMapping.Call(windows.FILE_MAP_WRITE, 0, uintptr(unsafe.Pointer(name)))
		h = windows.Handle(v)
	}
	if err != nil || h == 0 {
		if h != 0 {
			windows.CloseHandle(h)
		}
		return nil, errChanged
	}
	p := &probeChannel{mapping: h}
	p.view, err = windows.MapViewOfFile(h, windows.FILE_MAP_WRITE, 0, 0, size)
	if err != nil {
		p.close()
		return nil, err
	}
	event := func(suffix string, access uint32) (windows.Handle, error) {
		if create {
			return windows.CreateEvent(nil, 0, 0, eventKey(key, suffix))
		}
		return windows.OpenEvent(access, false, eventKey(key, suffix))
	}
	for i := range p.slots {
		s := &p.slots[i]
		s.view = p.view + uintptr(i)*probeSlotSize
		suffix := "probe-" + strconv.Itoa(i)
		s.request, err = event(suffix, windows.SYNCHRONIZE)
		if err == nil {
			s.reply, err = event(suffix+"-reply", windows.EVENT_MODIFY_STATE)
		}
		if err != nil {
			p.close()
			return nil, err
		}
	}
	return p, nil
}

func (s probeSlot) send(q probeRequest) error {
	copyGatewayBytes.Call(s.view, uintptr(unsafe.Pointer(&q)), unsafe.Sizeof(q))
	return windows.SetEvent(s.request)
}
func (s probeSlot) receive() (reply probeReply, ready bool) {
	r, err := windows.WaitForSingleObject(s.reply, 0)
	if err != nil {
		return reply, true
	}
	if r != windows.WAIT_OBJECT_0 {
		return reply, false
	}
	copyGatewayBytes.Call(uintptr(unsafe.Pointer(&reply)), s.view+unsafe.Sizeof(probeRequest{}), unsafe.Sizeof(reply))
	return reply, true
}

// Only the home worker runs these probes. Stop cancels libbox's running
// probe leases. Join the goroutines before releasing their mapped views.
func (p *probeChannel) serve(ctx context.Context, lines *connectionLines, eng outboundProber) func() {
	var wg sync.WaitGroup
	for _, slot := range p.slots {
		wg.Go(func() {
			for ctx.Err() == nil {
				r, err := windows.WaitForSingleObject(slot.request, 150)
				if err != nil || ctx.Err() != nil {
					return
				}
				if r != windows.WAIT_OBJECT_0 {
					continue
				}
				var q probeRequest
				copyGatewayBytes.Call(uintptr(unsafe.Pointer(&q)), slot.view, unsafe.Sizeof(q))
				reply := lines.query(eng, q)
				copyGatewayBytes.Call(slot.view+unsafe.Sizeof(q), uintptr(unsafe.Pointer(&reply)), unsafe.Sizeof(reply))
				if windows.SetEvent(slot.reply) != nil {
					return
				}
			}
		})
	}
	return wg.Wait
}
