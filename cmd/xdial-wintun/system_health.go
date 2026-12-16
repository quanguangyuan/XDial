package main

import (
	"errors"
	"net/netip"
	"slices"
)

// Only these fixed messages may reach the session window. Do not include
// gateway replies, adapter names, or the contents of the route table.
var (
	errSystemPeer       = errors.New("网关连接已中断，未自动重连。请检查网络后手动连接。")
	errSystemDevice     = errors.New("临时网卡不可用，已停止转发。")
	errSystemRouteLost  = errors.New("内网路由已丢失或改变，已断开 VPN。")
	errSystemOverlap    = errors.New("其他网络的路由与本次 VPN 冲突，已断开。请检查网络后手动连接。")
	errSystemDNSChanged = errors.New("临时网卡的 DNS 设置发生变化，已断开 VPN。")
)

func (w *webSession) endedStatus() string {
	if w.stopCause != nil {
		switch cause := w.stopCause(); cause {
		case errSystemPeer, errSystemDevice, errSystemRouteLost, errSystemOverlap, errSystemDNSChanged:
			return cause.Error()
		}
	}
	return "VPN 隧道已断开。未自动重连。"
}

func (p systemPlan) checkRoutes(own, other []netip.Prefix) error {
	found := make(map[netip.Prefix]bool, len(own))
	for _, prefix := range own {
		if prefix.Bits() <= 0 {
			return errSystemRouteLost
		}
		found[prefix] = true
	}
	for _, prefix := range other {
		if !prefix.IsValid() {
			return errSystemRouteLost
		}
		if prefix.Bits() > 0 && (prefix.Contains(p.local) || p.allowed.OverlapsPrefix(prefix)) {
			return errSystemOverlap
		}
	}
	for _, prefix := range p.routes {
		if !found[prefix] {
			return errSystemRouteLost
		}
	}
	return nil
}

func (p systemPlan) checkDNS(actual []netip.Addr) error {
	// Windows enumerates both families and may return IPv4-mapped addresses.
	var v4 []netip.Addr
	for _, addr := range actual {
		if a := addr.Unmap(); a.Is4() {
			v4 = append(v4, a)
		}
	}
	if !slices.Equal(v4, p.dns) {
		return errSystemDNSChanged
	}
	return nil
}
