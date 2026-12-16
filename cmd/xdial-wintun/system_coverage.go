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
		n += prefixSize(p)
	}
	return n
}

func (p systemPlan) coverageSummary() string {
	c := p.coverage
	all, permitted, unclaimed, active := ipv4Count(c.candidate), ipv4Count(c.permitted), ipv4Count(c.unclaimed), ipv4Count(p.allowed)
	return fmt.Sprintf("候选 %d 个地址，接入 %d 个（%d 条路由）\r\n网关扣除 %d · 本机已有路由 %d · 端点 %d", all, active, len(p.routes), all-permitted, permitted-unclaimed, unclaimed-active)
}

func (p systemPlan) routeList() string {
	return prefixList(p.routes)
}

// Keep the installed prefix intact even when a query covers only part of it.
// The coverage counts, in contrast, refer only to addresses inside the query.
func (p systemPlan) matchingRoutes(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return p.routeList()
	}
	var target netip.Prefix
	if strings.Contains(input, "/") {
		target, _ = queryPrefix(input)
	} else if addr, err := netip.ParseAddr(input); err == nil && addr.Is4() && addr.IsPrivate() {
		target = netip.PrefixFrom(addr, 32)
	}
	if !target.IsValid() {
		return ""
	}
	var matches []netip.Prefix
	for _, route := range p.routes {
		if route.Overlaps(target) {
			matches = append(matches, route)
		}
	}
	if len(matches) == 0 {
		return "没有匹配的接入路由。"
	}
	return prefixList(matches)
}

// Use the same canonical RFC 1918 boundary as the route builder. Never
// silently widen a host with a mask into the surrounding network.
func queryPrefix(input string) (netip.Prefix, string) {
	target, err := netip.ParsePrefix(input)
	if err != nil || !target.Addr().Is4() {
		return netip.Prefix{}, "请输入完整的 IPv4 网段，例如 10.1.2.0/24。"
	}
	if target != target.Masked() {
		return netip.Prefix{}, "请填写网段起始地址，或去掉掩码查询单个地址。"
	}
	if checkRoute(target, netip.IPv4Unspecified(), nil) != nil {
		return netip.Prefix{}, "网段必须完全位于私有 IPv4 范围内。"
	}
	return target, ""
}

func prefixSize(prefix netip.Prefix) uint64 {
	return uint64(1) << (32 - prefix.Bits())
}

// Both the scene compiler and the route builder produce disjoint prefixes.
// Overlapping CIDRs are nested, so even a /8 needs no address enumeration.
func countInPrefix(target netip.Prefix, prefixes []netip.Prefix) uint64 {
	var n uint64
	for _, block := range prefixes {
		if block.Overlaps(target) {
			if block.Bits() <= target.Bits() {
				return prefixSize(target)
			}
			n += prefixSize(block)
		}
	}
	return n
}

func (p systemPlan) explainPrefix(target netip.Prefix) string {
	total := prefixSize(target)
	active := countInPrefix(target, p.routes)
	if active == total {
		return fmt.Sprintf("全部接入 · %d / %d 个地址\r\n仅匹配本次路由，未测试连通性。", active, total)
	}
	// The result control has two lines. Show the largest deduction, breaking
	// ties in policy order so overlapping exclusions are counted only once.
	status := "部分接入"
	if active == 0 {
		status = "未接入"
	}
	remaining, largest := total, uint64(0)
	reason := ""
	deduct := func(next uint64, label string) {
		if n := remaining - next; n > largest {
			largest, reason = n, label
		}
		remaining = next
	}
	c := p.coverage
	deduct(countInPrefix(target, c.candidate.Prefixes()), "场景范围外")
	deduct(countInPrefix(target, c.included.Prefixes()), "网关范围外")
	deduct(countInPrefix(target, c.permitted.Prefixes()), "网关明确排除")
	deduct(countInPrefix(target, c.unclaimed.Prefixes()), "本机已有路由")
	deduct(active, "隧道或网关端点")
	return fmt.Sprintf("%s · %d / %d 个地址\r\n主要原因 · %s %d 个地址", status, active, total, reason, largest)
}

func (p systemPlan) explainTarget(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return "输入 IPv4 或网段筛选路由，清空可查看全部。仅本地匹配，不测试连通性。"
	}
	if strings.Contains(input, "/") {
		target, hint := queryPrefix(input)
		if hint != "" {
			return hint
		}
		return p.explainPrefix(target)
	}
	addr, err := netip.ParseAddr(input)
	if err != nil || !addr.Is4() {
		return "请输入完整的 IPv4 地址或私网 CIDR，不含域名或端口。"
	}
	switch p.excludedBy(addr) {
	case outsidePrivate:
		return "未接入 · 仅支持私有 IPv4 地址。"
	case outsideScene:
		return "未接入 · 本次所选场景未将此地址分配给该 VPN。"
	case outsideInclude:
		return "未接入 · 网关下发的接入范围不含此地址。"
	case gatewayExcluded:
		return "未接入 · 网关明确排除了此地址。"
	case existingRoute:
		return "未接入 · 保留了本机已有的路由。"
	case tunnelAddress:
		return "未接入 · 这是本次隧道分配给本机的地址。"
	case gatewayAddress:
		return "未接入 · 保留了 VPN 服务器的原有连接路径。"
	}
	for _, prefix := range p.routes {
		if prefix.Contains(addr) {
			return "已接入 · 匹配 " + prefix.String() + "。未测试连通性。"
		}
	}
	return "无法确认本次路由。"
}
