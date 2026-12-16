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
	targets, hint := parseSceneTargets(input)
	if hint != "" {
		return ""
	}
	var matches []netip.Prefix
	for _, route := range p.routes {
		for _, target := range targets.blocks {
			if route.Overlaps(target) {
				matches = append(matches, route)
				break // Several separate targets can share one installed route.
			}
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

// Each successive snapshot is a subset of the previous one. The summary
// and detail view must attribute an address to the first stage that removed it.
type coverageStage struct {
	keep  *netipx.IPSet
	label string
}

func (p systemPlan) stages() [5]coverageStage {
	c := p.coverage
	return [5]coverageStage{
		{c.candidate, "场景范围外"},
		{c.included, "网关范围外"},
		{c.permitted, "网关明确排除"},
		{c.unclaimed, "本机已有路由"},
		{p.allowed, "隧道或网关端点"},
	}
}

// Clip before taking differences. Never enumerate hosts or display routes
// outside the query. Endpoints are the only final deductions and may form
// an adjacent /31, so keep their individual reasons even in that case.
func (p systemPlan) excludedRanges(input string) string {
	targets, hint := parseSceneTargets(input)
	if hint != "" {
		return ""
	}
	if targets.total == 0 {
		return "输入私网 IPv4 或网段，多个目标用逗号分隔。"
	}
	var remaining netipx.IPSetBuilder
	for _, block := range targets.blocks {
		remaining.AddPrefix(block)
	}
	var groups []string
	for _, stage := range p.stages() {
		dropped := remaining.Clone()
		dropped.RemoveSet(stage.keep)
		set, err := dropped.IPSet()
		if err != nil {
			return "无法确认未接入范围。"
		}
		remaining.Intersect(stage.keep)
		n := ipv4Count(set)
		if n == 0 {
			continue
		}
		if stage.keep != p.allowed {
			groups = append(groups, fmt.Sprintf("%s · %d 个地址\r\n%s", stage.label, n, prefixList(set.Prefixes())))
			continue
		}
		if n > 2 {
			return "无法确认未接入范围。"
		}
		for _, r := range set.Ranges() {
			for addr := r.From(); ; addr = addr.Next() {
				label := "VPN 服务器地址"
				if p.excludedBy(addr) == tunnelAddress {
					label = "本机隧道地址"
				}
				groups = append(groups, label+" · "+addr.String()+"/32")
				if addr == r.To() {
					break
				}
			}
		}
	}
	if len(groups) == 0 {
		return "查询范围已全部接入。"
	}
	return strings.Join(groups, "\r\n\r\n")
}

func (p systemPlan) explainTargets(targets sceneTargets) string {
	total := targets.total
	active := targets.count(p.routes)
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
	for _, stage := range p.stages() {
		next := targets.count(stage.keep.Prefixes())
		if n := remaining - next; n > largest {
			largest, reason = n, stage.label
		}
		remaining = next
	}
	return fmt.Sprintf("%s · %d / %d 个地址\r\n主要原因 · %s %d 个地址", status, active, total, reason, largest)
}

func (p systemPlan) explainTarget(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return "输入私网 IPv4 或网段，多个目标用逗号分隔。仅本地匹配，不测试连通性。"
	}
	if strings.ContainsAny(input, "/,，") {
		targets, hint := parseSceneTargets(input)
		if hint != "" {
			return hint
		}
		return p.explainTargets(targets)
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
