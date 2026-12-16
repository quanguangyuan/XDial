package main

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"slices"
	"sync/atomic"
)

// Counters are per tunnel and cover all applications. Inspect only IPv4,
// UDP and the fixed DNS header. Never collect names or answer addresses.
type systemDNSStats struct {
	queries, replies, failures atomic.Uint64
}

func (m *systemDNSStats) observe(p systemPlan, b []byte, inbound bool) {
	// Called only after accepts has checked the IP header length and scope.
	if b[9] != 17 || binary.BigEndian.Uint16(b[6:8])&0x3fff != 0 {
		return
	}
	udp := b[int(b[0]&15)*4:]
	if len(udp) < 20 || int(binary.BigEndian.Uint16(udp[4:6])) != len(udp) {
		return
	}
	addr, port := 16, 2
	if inbound {
		addr, port = 12, 0
	}
	if binary.BigEndian.Uint16(udp[port:]) != 53 || !slices.Contains(p.dns, netip.AddrFrom4([4]byte(b[addr:]))) {
		return
	}
	flags := binary.BigEndian.Uint16(udp[10:12])
	if (flags&0x8000 != 0) != inbound || flags&0x7800 != 0 || binary.BigEndian.Uint16(udp[12:14]) != 1 {
		return
	}
	if !inbound {
		m.queries.Add(1)
		return
	}
	m.replies.Add(1)
	if flags&15 != 0 {
		m.failures.Add(1)
	}
}

func (m *systemDNSStats) summary() string {
	if m == nil || m.queries.Load() == 0 {
		return "尚未看到发往 VPN DNS 的 UDP 查询"
	}
	return fmt.Sprintf("UDP DNS  查询 %d · 回复 %d · 错误 %d", m.queries.Load(), m.replies.Load(), m.failures.Load())
}
