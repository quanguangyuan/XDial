package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"

	"github.com/kafeifei/xdial/core/config"
)

var errScopedRules = errors.New("按网段连接需要至少一条启用的普通 IPv4 网段规则。出口仅限同一条 VPN 和直连（阻断），不支持组、域名及复合规则。")

// Both the dial and F7 receive the first failing condition without raw values.
type scopeIssue string

func (e scopeIssue) Error() string { return string(e) }
func (e scopeIssue) Unwrap() error { return errScopedRules }

// Compile only the active scene's validated local address conditions. Never
// pass credentials, unrelated profiles or remote resources to the packet plan.
// The shared compiler orders rules and sing-box performs all matching.
func scopedRules(p *config.Profile, target netip.Prefix, name string) (string, error) {
	return compileScope(p, target, name, false)
}

// Domain conditions are permitted only for offline comparison and synthetic
// test fixtures. Worker startup always calls scopedRules, which rejects them.
func compileScope(p *config.Profile, target netip.Prefix, name string, compare bool) (string, error) {
	raw, err := compileScopePolicy(p, compare)
	if err != nil {
		return "", err
	}
	if target.Bits() != 32 || checkRoute(target, netip.IPv4Unspecified(), nil) != nil {
		return "", scopeIssue("请在 F4 设置单个私网 IPv4 目标后再预览。")
	}
	return scopedPacketConfig([]byte(raw), target, name)
}

// Validate the shared compiler output before choosing the capture mechanism.
func compileScopePolicy(p *config.Profile, compare bool) (string, error) {
	if p == nil {
		return "", errScopedRules
	}
	sc, line := p.ActiveScenario(), p.ActiveVPNLine()
	if sc == nil || sc.ID != p.ActiveScenarioID {
		return "", scopeIssue("场景不存在，请刷新配置库。")
	}
	if len(sc.Bindings) == 0 {
		return "", scopeIssue("请先在 F6 绑定至少一条 IPv4 网段规则。")
	}
	if len(sc.MatchOrder) != 0 || sc.DefaultSubscriptionID != "" {
		return "", scopeIssue("暂不支持交错顺序或订阅默认出口。")
	}
	if line == nil || line.ID == "" || line.ID == "direct" || line.AllowInsecure || line.VPNServer == "" {
		return "", scopeIssue("场景需要一条已启用且校验证书的 VPN 线路。")
	}
	valid := func(id string) bool { return id == line.ID || id == "direct" }
	if !valid(sc.DefaultLineID) {
		return "", scopeIssue("默认出口仅支持同一条 VPN 或直连（阻断）。")
	}
	isolated := &config.Profile{ActiveScenarioID: sc.ID, Scenarios: []config.Scenario{{ID: sc.ID, Name: "Capture", DefaultLineID: sc.DefaultLineID, Bindings: slices.Clone(sc.Bindings)}}, Lines: []config.Line{{ID: line.ID, Name: "Selected VPN", Type: config.LineTypeVPN, Enabled: true, VPNServer: "vpn.example.invalid"}}}
	for i, b := range sc.Bindings {
		issue := func(reason string) error { return scopeIssue(fmt.Sprintf("第 %d 条映射%s", i+1, reason)) }
		r := p.FindRuleSet(b.RuleSetID)
		switch {
		case !valid(b.LineID) || b.SubscriptionID != "":
			return "", issue("的出口不支持，仅可使用同一条 VPN 或直连（阻断）。")
		case r == nil || !r.Enabled || r.ID == "":
			return "", issue("引用了缺失或停用的规则。")
		case isolated.FindRuleSet(r.ID) != nil:
			return "", issue("重复绑定了同一条规则。")
		case len(b.ConditionIDs) > 0 || !simpleManual(r):
			return "", issue("需要普通手动规则，不支持订阅或复合条件。")
		case len(r.Domains) != 0 && (!compare || len(r.CIDRs) != 0):
			return "", issue("含域名，单目标模式仅支持 IPv4 网段。")
		case len(r.CIDRs) == 0 && len(r.Domains) == 0:
			return "", issue("没有 IPv4 网段。")
		}
		for _, block := range r.CIDRs {
			prefix, err := netip.ParsePrefix(block)
			if err != nil || !prefix.Addr().Is4() || prefix != prefix.Masked() {
				return "", issue("含无效网段或 IPv6，请改用 IPv4 网络地址。")
			}
		}
		isolated.RuleSets = append(isolated.RuleSets, config.RuleSet{ID: r.ID, Name: "Network", Type: r.Type, Enabled: true, Invert: r.Invert, Domains: slices.Clone(r.Domains), CIDRs: slices.Clone(r.CIDRs)})
	}
	plan, err := config.BuildConnectionPlan(isolated)
	if err != nil || len(plan.Warnings) > 0 {
		return "", errScopedRules
	}
	data, err := config.GenerateSingBoxFor(isolated, 0, "", config.PlatformNE, "")
	if err != nil {
		return "", errScopedRules
	}
	var doc, route editObject
	var rows, policy []editObject
	if json.Unmarshal(data, &doc) != nil || json.Unmarshal(doc["route"], &route) != nil || json.Unmarshal(route["rules"], &rows) != nil {
		return "", errScopedRules
	}
	// Only allow the expected address-only compiler output. No sniff, DNS
	// interception, resolver or implicit direct fallback for the captured host.
	for _, row := range rows {
		if row["outbound"] == nil {
			switch string(row["action"]) {
			case "\"sniff\"", "\"hijack-dns\"", "\"resolve\"":
				continue
			}
			return "", errScopedRules
		}
		if len(policy) >= len(sc.Bindings) {
			return "", errScopedRules
		}
		b := sc.Bindings[len(policy)]
		expected := p.FindRuleSet(b.RuleSetID)
		// A missing or spurious inversion bit would reverse the chosen outlet.
		if expected.Invert {
			if len(row) != 3 || string(row["invert"]) != "true" {
				return "", errScopedRules
			}
		} else if len(row) != 2 {
			return "", errScopedRules
		}
		field, values := "ip_cidr", expected.CIDRs
		if compare && len(expected.Domains) > 0 {
			field, values = "domain_suffix", expected.Domains
		}
		var compiled []string
		if json.Unmarshal(row[field], &compiled) != nil || !slices.Equal(compiled, values) {
			return "", errScopedRules
		}
		if b.LineID == "direct" && string(row["outbound"]) == "\"direct\"" {
			delete(row, "outbound")
			row["action"] = editJSON("reject")
		} else if b.LineID != line.ID || string(row["outbound"]) != "\"vpn\"" {
			return "", errScopedRules
		}
		policy = append(policy, row)
	}
	if len(policy) != len(sc.Bindings) {
		return "", errScopedRules
	}
	if sc.DefaultLineID == "direct" && string(route["final"]) == "\"direct\"" {
		policy = append(policy, editObject{"ip_cidr": editJSON([]string{"0.0.0.0/0", "::/0"}), "action": editJSON("reject")})
	} else if sc.DefaultLineID != line.ID || string(route["final"]) != "\"vpn\"" {
		return "", errScopedRules
	}
	route["rules"] = editJSON(policy)
	route["final"] = editJSON("vpn")
	doc["route"] = editJSON(route)
	return string(editJSON(doc)), nil
}

// Pin the effective packet policy and target to the launch nonce. The
// generated packet document has no secrets or profile-specific labels.
func (c catalog) librarySignal(nonce, lib string, target netip.Prefix) (string, error) {
	if err := c.checkSnapshot(lib); err != nil {
		return "", err
	}
	raw, err := config.ProfileLibraryRuntime(lib)
	if err != nil {
		return "", errLibrary
	}
	p, err := config.ParseProfile([]byte(raw))
	if err != nil {
		return "", errLibrary
	}
	cfg, err := scopedRules(p, target, "XDial-Policy")
	if err != nil {
		return "", err
	}
	return c.signalID(fmt.Sprintf("%s-rules-%x", nonce, sha256.Sum256([]byte(cfg)))), nil
}
