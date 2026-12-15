package main

import (
	"encoding/json"
	"errors"
	"net/netip"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

var errCompareInput = errors.New("请填写一个或两个不同的域名和一个私网 IPv4 地址，不含端口、路径或网段长度。")

// The temporary host is metadata only. Never resolve, persist or echo it.
func (c catalog) compareDomain(lib, id, host, ip, other string) (string, error) {
	if err := c.checkSnapshot(lib); err != nil {
		return "", err
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil || !addr.Is4() || !addr.IsPrivate() {
		return "", errCompareInput
	}
	names := []string{host}
	if strings.TrimSpace(other) != "" {
		names = append(names, other)
	}
	for i, input := range names {
		input = strings.TrimSpace(input)
		parsed, err := manualTokens(input, false)
		if err != nil || len(parsed) != 1 || strings.ContainsAny(input, " ,，\r\n\t") {
			return "", errCompareInput
		}
		names[i] = parsed[0]
	}
	if len(names) == 2 && names[0] == names[1] {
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
	check, err := checkUnnamedTarget(cfg, target, count)
	if err != nil {
		return "", err
	}
	plain := check.plain
	var body strings.Builder
	body.WriteString(check.message() + "\n\n")
	body.WriteString("能识别域名（如 HTTP Host、TLS SNI）\n")
	var first previewOutcome
	for i, name := range names {
		named, err := matchPreview(cfg, target, count, name)
		if err != nil {
			return "", err
		}
		if i == 0 {
			first = named
		}
		if len(names) == 2 {
			body.WriteString([]string{"域名 A · ", "域名 B · "}[i])
		}
		body.WriteString(named.text + "\n" + fallbackSummary(named, plain) + "\n\n")
		if i == 1 {
			body.WriteString(pairSummary(first, named) + "\n\n")
		}
	}
	body.WriteString("未识别到域名（含首包不完整或超时），仅有相同 IP\n" + plain.text + "\n\n仅按 F6 顺序模拟，直连按阻断处理。实际拨号尚不支持域名规则。")
	return body.String(), nil
}

func fallbackSummary(named, plain previewOutcome) string {
	switch {
	case named.vpn && !plain.vpn:
		return "未识别到域名时，从走 VPN 变为阻断。"
	case !named.vpn && plain.vpn:
		return "注意，未识别到域名时，从阻断变为走 VPN。请检查 IP 规则和默认出口。"
	default:
		return "是否识别到域名不影响此目标的出口。"
	}
}

// Only evaluate the numeric destination of this compiled single-target plan.
// Never treat the user's example hostname as proof the name will be present.
type unnamedTargetCheck struct {
	plain   previewOutcome
	blocked bool
}

func checkUnnamedTarget(cfg string, target netip.Prefix, bindings int) (unnamedTargetCheck, error) {
	if !target.Addr().Is4() || !target.Addr().IsPrivate() || target.Bits() != 32 {
		return unnamedTargetCheck{}, errScopedRules
	}
	var doc struct {
		Inbounds []struct {
			Routes []string `json:"route_address"`
		}
	}
	if json.Unmarshal([]byte(cfg), &doc) != nil || len(doc.Inbounds) != 1 || len(doc.Inbounds[0].Routes) != 1 || doc.Inbounds[0].Routes[0] != target.String() {
		return unnamedTargetCheck{}, errScopedRules
	}
	plain, err := matchPreview(cfg, target, bindings, "")
	if err != nil {
		return unnamedTargetCheck{}, err
	}
	return unnamedTargetCheck{plain: plain, blocked: !plain.vpn}, nil
}

func (c unnamedTargetCheck) message() string {
	if !c.blocked {
		return "无域名阻断检查未通过。请在 F6 核对网段顺序及默认出口，确保仅凭 IP 时阻断。"
	}
	return "无域名阻断检查通过，仅限此 IP 的离线预测。"
}

// Compare the winning F6 positions, not the translated description or just
// the final outbound. The two names represent separate flows to the same IP.
func pairSummary(a, b previewOutcome) string {
	switch {
	case a.vpn != b.vpn:
		return "同一 IP 的两个域名出口不同，仅凭 IP 无法区分。此对比按独立连接计算，不适用于复用同一连接的请求。"
	case a.binding != b.binding:
		return "两个域名的出口相同，但匹配路径不同。调整 F6 顺序时请分别核对。"
	case a.binding == 0:
		return "两个域名都使用默认出口。请检查 F6 是否已绑定对应的域名规则。"
	case a.domain:
		return "两个域名都命中同一条域名映射。若需区分，请在 F6 将更具体的后缀排在前面。"
	default:
		return "两个域名都由同一条网段映射决定。若需区分，请在 F6 检查域名规则是否排在它之前。"
	}
}
