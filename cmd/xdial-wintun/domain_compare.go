package main

import (
	"errors"
	"net/netip"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

var errCompareInput = errors.New("请填写一个域名和一个私网 IPv4 地址，不含端口、路径或网段长度。")

// The temporary host is metadata only. Never resolve, persist or echo it.
func (c catalog) compareDomain(lib, id, host, ip string) (string, error) {
	if err := c.checkSnapshot(lib); err != nil {
		return "", err
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil || !addr.Is4() || !addr.IsPrivate() {
		return "", errCompareInput
	}
	host = strings.TrimSpace(host)
	names, err := manualTokens(host, false)
	if err != nil || len(names) != 1 || strings.ContainsAny(host, " ,，\r\n\t") {
		return "", errCompareInput
	}
	target := netip.PrefixFrom(addr, 32)
	raw, err := config.ProfileLibraryRuntime(lib)
	if err != nil {
		return "", errLibrary
	}
	p, err := config.ParseProfile([]byte(raw))
	if err != nil {
		return "", errLibrary
	}
	p.ActiveScenarioID = id
	cfg, err := compileScope(p, target, "XDial-Compare", true)
	if err != nil {
		return "", err
	}
	count := len(p.ActiveScenario().Bindings)
	named, err := matchPreview(cfg, target, count, names[0])
	if err != nil {
		return "", err
	}
	plain, err := matchPreview(cfg, target, count, "")
	if err != nil {
		return "", err
	}
	summary := "是否识别到域名不影响此目标的出口。"
	switch {
	case named.vpn && !plain.vpn:
		summary = "未识别到域名时，此目标将从走 VPN 变为阻断。"
	case !named.vpn && plain.vpn:
		summary = "注意，未识别到域名时，此目标将从阻断变为走 VPN。请检查 IP 规则和默认出口。"
	}
	return summary + "\n\n能识别域名（如 HTTP Host、TLS SNI）\n" + named.text + "\n\n未识别到域名（含首包不完整或超时），仅有相同 IP\n" + plain.text + "\n\n仅按 F6 顺序模拟，直连按阻断处理。实际拨号尚不支持域名规则。", nil
}
