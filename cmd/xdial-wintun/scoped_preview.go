package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"

	"github.com/kafeifei/xdial/core/config"
	"github.com/sagernet/sing-box/adapter"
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
	var doc struct {
		Route struct {
			Final string
			Rules []struct {
				Action, Outbound string
				CIDRs            []string `json:"ip_cidr"`
			}
		}
	}
	if json.Unmarshal([]byte(cfg), &doc) != nil || doc.Route.Final != "vpn" || bindings < 1 || len(doc.Route.Rules) < bindings || len(doc.Route.Rules) > bindings+1 {
		return "", errScopedRules
	}
	var metadata adapter.InboundContext
	metadata.Destination.Addr = target.Addr()
	for i, row := range doc.Route.Rules {
		if len(row.CIDRs) == 0 {
			return "", errScopedRules
		}
		item, err := rule.NewIPCIDRItem(false, row.CIDRs)
		if err != nil {
			return "", errScopedRules
		}
		if !item.Match(&metadata) {
			continue
		}
		if i == bindings && row.Action == "reject" && row.Outbound == "" {
			return "未命中映射 → 默认直连改为阻断", nil
		}
		if i >= bindings {
			return "", errScopedRules
		}
		switch {
		case row.Action == "reject" && row.Outbound == "":
			return fmt.Sprintf("命中第 %d 条映射 → 直连改为阻断", i+1), nil
		case row.Action == "" && row.Outbound == "vpn":
			return fmt.Sprintf("命中第 %d 条映射 → VPN", i+1), nil
		default:
			return "", errScopedRules
		}
	}
	if len(doc.Route.Rules) != bindings {
		return "", errScopedRules
	}
	return "未命中映射 → 默认 VPN", nil
}
