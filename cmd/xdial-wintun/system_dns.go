package main

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
)

const maxSystemDNS = 3

type dnsCounts struct {
	queries, replies, failures atomic.Uint64
}

// Counters are per tunnel and cover all applications. Inspect only IPv4,
// UDP and the fixed DNS header. Never collect names or answer addresses.
type systemDNSStats struct {
	dnsCounts
	byServer [maxSystemDNS]dnsCounts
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
	if binary.BigEndian.Uint16(udp[port:]) != 53 {
		return
	}
	i := slices.Index(p.dns, netip.AddrFrom4([4]byte(b[addr:])))
	if i < 0 || i >= len(m.byServer) {
		return
	}
	flags := binary.BigEndian.Uint16(udp[10:12])
	if (flags&0x8000 != 0) != inbound || flags&0x7800 != 0 || binary.BigEndian.Uint16(udp[12:14]) != 1 {
		return
	}
	m.dnsCounts.add(inbound, flags)
	m.byServer[i].add(inbound, flags)
}

func (m *dnsCounts) add(inbound bool, flags uint16) {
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

// Render only the validated adapter list, in Windows preference order.
// The counters are indexed by the same immutable plan and store no addresses.
func (m *systemDNSStats) details(p systemPlan) string {
	var b strings.Builder
	for i, addr := range p.dns {
		route := "未匹配路由"
		for _, prefix := range p.routes {
			if prefix.Contains(addr) {
				route = prefix.String()
				break
			}
		}
		fmt.Fprintf(&b, "DNS %d　%s → %s\r\n", i+1, addr, route)
		if m == nil || i >= len(m.byServer) {
			b.WriteString("暂无统计\r\n\r\n")
			continue
		}
		c := &m.byServer[i]
		fmt.Fprintf(&b, "查询 %d · 回复 %d · 错误 %d\r\n\r\n", c.queries.Load(), c.replies.Load(), c.failures.Load())
	}
	b.WriteString("仅统计本次隧道内所有应用的普通 UDP DNS。\r\n缓存和加密 DNS 可能不产生这些查询。")
	return b.String()
}
