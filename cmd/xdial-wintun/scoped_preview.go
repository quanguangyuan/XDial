package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"

	"github.com/kafeifei/xdial/core/config"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/route/rule"
)

// Evaluate only the address-only program accepted by scopedRules. The same
// sing-box destination item as the router needs no host network or resolver.
func scopedPreview(p *config.Profile, target netip.Prefix) string {
	const title = "按场景网段连接 · 单目标预测\n"
	cfg, err := scopedRules(p, target, "XDial-Policy")
	if err != nil {
		var issue scopeIssue
		if errors.As(err, &issue) {
			return title + issue.Error()
		}
		return title + "无法生成单目标策略，请检查规则和出口。"
	}
	result, err := previewDecision(cfg, target, len(p.ActiveScenario().Bindings))
	if err != nil {
		return title + "无法确认匹配结果。"
	}
	return title + result + "\n普通拨盘仅走 VPN。预测不代表已转发。"
}

func previewDecision(cfg string, target netip.Prefix, bindings int) (string, error) {
	return previewWithName(cfg, target, bindings, "")
}

func previewWithName(cfg string, target netip.Prefix, bindings int, host string) (string, error) {
	decision, err := matchPreview(cfg, target, bindings, host)
	return decision.text, err
}

// Keep the outcome separate from the localized description. Two different
// rules can still lead to the same outlet.
type previewOutcome struct {
	binding int // One-based F6 position, zero for the default.
	domain  bool
	text    string
	vpn     bool
}

func matchPreview(cfg string, target netip.Prefix, bindings int, host string) (previewOutcome, error) {
	var doc struct {
		Route struct {
			Final string
			Rules []struct {
				Action, Outbound string
				Invert           bool
				Suffixes         []string `json:"domain_suffix"`
				CIDRs            []string `json:"ip_cidr"`
			}
		}
	}
	if json.Unmarshal([]byte(cfg), &doc) != nil || doc.Route.Final != "vpn" || bindings < 1 || len(doc.Route.Rules) < bindings || len(doc.Route.Rules) > bindings+1 {
		return previewOutcome{}, errScopedRules
	}
	excluded := 0
	result := func(text string, vpn bool, binding int, domain bool) previewOutcome {
		if excluded > 0 {
			text = fmt.Sprintf("第 %d 条排除该目标，继续匹配\n%s", excluded, text)
		}
		return previewOutcome{text: text, vpn: vpn, binding: binding, domain: domain}
	}
	for i, row := range doc.Route.Rules {
		if (len(row.CIDRs) == 0) == (len(row.Suffixes) == 0) || len(row.Suffixes) > 0 && row.Invert {
			return previewOutcome{}, errScopedRules
		}
		var metadata adapter.InboundContext
		metadata.Destination.Addr = target.Addr()
		metadata.Domain = host
		item, err := rule.NewDefaultHeadlessRule(context.Background(), option.DefaultHeadlessRule{DomainSuffix: row.Suffixes, IPCIDR: row.CIDRs, Invert: row.Invert})
		if err != nil {
			return previewOutcome{}, errScopedRules
		}
		if !item.Match(&metadata) {
			if row.Invert && excluded == 0 {
				excluded = i + 1
			}
			continue
		}
		if i == bindings && row.Action == "reject" && row.Outbound == "" {
			return result("未命中映射 → 默认直连改为阻断", false, 0, false), nil
		}
		if i >= bindings {
			return previewOutcome{}, errScopedRules
		}
		label := fmt.Sprintf("命中第 %d 条映射", i+1)
		if len(row.Suffixes) > 0 {
			label += "（域名后缀）"
		}
		if row.Invert {
			label += "（排除范围外）"
		}
		switch {
		case row.Action == "reject" && row.Outbound == "":
			return result(label+" → 直连改为阻断", false, i+1, len(row.Suffixes) > 0), nil
		case row.Action == "" && row.Outbound == "vpn":
			return result(label+" → VPN", true, i+1, len(row.Suffixes) > 0), nil
		default:
			return previewOutcome{}, errScopedRules
		}
	}
	if len(doc.Route.Rules) != bindings {
		return previewOutcome{}, errScopedRules
	}
	return result("未命中映射 → 默认 VPN", true, 0, false), nil
}
