package main

import (
	"fmt"
	"net/netip"
	"strings"
)

// Share the ordering with the connected window's per-address lookup.
// Only fixed categories and aggregate counts survive a failed plan.
type scopeReason uint16

const (
	outsidePrivate scopeReason = 1 << iota
	outsideScene
	outsideInclude
	gatewayExcluded
	existingRoute
	tunnelAddress
	gatewayAddress
)

func (p systemPlan) excludedBy(addr netip.Addr) scopeReason {
	c := p.coverage
	switch {
	case !addr.Is4() || (!addr.IsPrivate() && !c.candidate.Contains(addr)):
		return outsidePrivate
	case !c.candidate.Contains(addr):
		return outsideScene
	case !c.included.Contains(addr):
		return outsideInclude
	case !c.permitted.Contains(addr):
		return gatewayExcluded
	case !c.unclaimed.Contains(addr):
		return existingRoute
	case addr == p.local:
		return tunnelAddress
	case !p.allowed.Contains(addr):
		return gatewayAddress
	}
	return 0
}

type systemPlanIssue struct {
	cause                           error
	reasons                         scopeReason
	candidate, permitted, remaining uint64
	scoped                          bool
}

func (e *systemPlanIssue) Unwrap() error { return e.cause }
func (e *systemPlanIssue) Error() string {
	if e.cause == errSystemDNS {
		return "没有可用的 VPN DNS"
	}
	return "没有可接入的私网路由"
}

func (p systemPlan) issue(cause error, reasons scopeReason) *systemPlanIssue {
	c := p.coverage
	return &systemPlanIssue{cause: cause, reasons: reasons, scoped: c.scoped, candidate: ipv4Count(c.candidate), permitted: ipv4Count(c.permitted), remaining: ipv4Count(p.allowed)}
}

// Report the first stage that left no addresses, including when the last
// remaining address was reserved for the adapter or the gateway itself.
func (p systemPlan) emptyRouteIssue(gateway netip.Addr) *systemPlanIssue {
	c := p.coverage
	var reason scopeReason
	switch {
	case ipv4Count(c.candidate) == 0:
		reason = outsideScene
	case ipv4Count(c.included) == 0:
		reason = outsideInclude
	case ipv4Count(c.permitted) == 0:
		reason = gatewayExcluded
	case ipv4Count(c.unclaimed) == 0:
		reason = existingRoute
	default:
		if c.unclaimed.Contains(p.local) {
			reason = tunnelAddress
		}
		if c.unclaimed.Contains(gateway) {
			reason |= gatewayAddress
		}
	}
	return p.issue(errSystemScope, reason)
}

func (e *systemPlanIssue) details() [4]string {
	lines := [4]string{e.Error() + " · 未创建临时网卡", fmt.Sprintf("地址数　候选 %d · 网关允许 %d · 剩余 %d", e.candidate, e.permitted, e.remaining)}
	if e.reasons == 0 {
		lines[2] = "网关没有下发 DNS 服务器。"
		return lines
	}
	var labels []string
	for _, item := range []struct {
		flag  scopeReason
		label string
	}{
		{outsidePrivate, "非私网或无效"}, {outsideScene, "场景未包含"}, {outsideInclude, "网关范围外"},
		{gatewayExcluded, "网关明确排除"}, {existingRoute, "本机已有路由"}, {tunnelAddress | gatewayAddress, "隧道端点保留"},
	} {
		if e.reasons&item.flag != 0 {
			labels = append(labels, item.label)
		}
	}
	split := min(3, len(labels))
	lines[2] = strings.Join(labels[:split], " · ")
	lines[3] = strings.Join(labels[split:], " · ")
	return lines
}

func (e *systemPlanIssue) advice() string {
	switch {
	case e.reasons&outsideScene != 0:
		return "请在 F6 核对本次所选场景的 VPN 网段及顺序，范围需覆盖 VPN DNS。"
	case e.reasons&existingRoute != 0:
		return "请核对本机网络或其他 VPN 的重叠网段。已有路由保持不变。"
	case e.reasons&outsideInclude != 0 && e.scoped && e.cause == errSystemScope:
		return "场景与网关范围没有交集。请核对 F6 网段和所选 VPN 线路。"
	case e.reasons&(outsideInclude|gatewayExcluded) != 0:
		return "请核对网关下发的接入和排除网段，确认 VPN DNS 在允许范围内。"
	case e.reasons&(tunnelAddress|gatewayAddress) != 0:
		return "本机隧道地址和网关地址不能作为接入目标。请核对网段与 DNS。"
	default:
		return "请核对网关是否下发了可用的私网 IPv4 DNS 服务器。"
	}
}
