package main

import (
	"fmt"
	"net/netip"
	"strings"

	"go4.org/netipx"
)

// Immutable snapshots from the actual route builder. Keep only in-scope
// addresses, never an independent copy of the machine's routing table.
type systemCoverage struct {
	scoped                                    bool
	candidate, included, permitted, unclaimed *netipx.IPSet
}

func (c systemCoverage) mode() string {
	if c.scoped {
		return "场景网段"
	}
	return "网关范围"
}

// Count addresses, not prefixes. A single exclusion can increase the
// number of installed prefixes while shrinking the effective range.
func ipv4Count(set *netipx.IPSet) uint64 {
	var n uint64
	for _, p := range set.Prefixes() {
		n += uint64(1) << (32 - p.Bits())
	}
	return n
}

func (p systemPlan) coverageSummary() string {
	c := p.coverage
	all, permitted, unclaimed, active := ipv4Count(c.candidate), ipv4Count(c.permitted), ipv4Count(c.unclaimed), ipv4Count(p.allowed)
	return fmt.Sprintf("候选 %d 个地址，接入 %d 个（%d 条路由）\r\n网关扣除 %d · 本机已有路由 %d · 端点 %d", all, active, len(p.routes), all-permitted, permitted-unclaimed, unclaimed-active)
}

func (p systemPlan) routeList() string {
	var b strings.Builder
	for i, r := range p.routes {
		if i > 0 {
			b.WriteString("\r\n")
		}
		b.WriteString(r.String())
	}
	return b.String()
}

func (p systemPlan) explainTarget(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return "输入目标 IPv4 查看本次路由。仅本地匹配，不测试连通性。"
	}
	addr, err := netip.ParseAddr(input)
	if err != nil || !addr.Is4() {
		return "请输入完整的 IPv4 地址，不含域名、端口或掩码。"
	}
	c := p.coverage
	switch {
	case !addr.IsPrivate():
		return "未接入 · 仅支持私有 IPv4 地址。"
	case !c.candidate.Contains(addr):
		return "未接入 · 当前场景未将此地址分配给该 VPN。"
	case !c.included.Contains(addr):
		return "未接入 · 网关下发的接入范围不含此地址。"
	case !c.permitted.Contains(addr):
		return "未接入 · 网关明确排除了此地址。"
	case !c.unclaimed.Contains(addr):
		return "未接入 · 保留了本机已有的路由。"
	case addr == p.local:
		return "未接入 · 这是本次隧道分配给本机的地址。"
	case !p.allowed.Contains(addr):
		return "未接入 · 保留了 VPN 服务器的原有连接路径。"
	}
	for _, prefix := range p.routes {
		if prefix.Contains(addr) {
			return "已接入 · 匹配 " + prefix.String() + "。未测试连通性。"
		}
	}
	return "无法确认本次路由。"
}
