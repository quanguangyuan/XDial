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

// Compile only the active scene's validated local address conditions. Never
// pass credentials, unrelated profiles or remote resources to the packet plan.
// The shared compiler orders rules and sing-box performs all matching.
func scopedRules(p *config.Profile, target netip.Prefix, name string) (string, error) {
	if p == nil || target.Bits() != 32 || checkRoute(target, netip.IPv4Unspecified(), nil) != nil {
		return "", errScopedRules
	}
	sc, line := p.ActiveScenario(), p.ActiveVPNLine()
	if sc == nil || sc.ID != p.ActiveScenarioID || len(sc.Bindings) == 0 || len(sc.MatchOrder) != 0 || sc.DefaultSubscriptionID != "" || line == nil || line.ID == "" || line.ID == "direct" || line.AllowInsecure {
		return "", errScopedRules
	}
	valid := func(id string) bool { return id == line.ID || id == "direct" }
	if !valid(sc.DefaultLineID) {
		return "", errScopedRules
	}
	isolated := &config.Profile{ActiveScenarioID: sc.ID, Scenarios: []config.Scenario{{ID: sc.ID, Name: "Capture", DefaultLineID: sc.DefaultLineID, Bindings: slices.Clone(sc.Bindings)}}, Lines: []config.Line{{ID: line.ID, Name: "Selected VPN", Type: config.LineTypeVPN, Enabled: true, VPNServer: "vpn.example.invalid"}}}
	for _, b := range sc.Bindings {
		r := p.FindRuleSet(b.RuleSetID)
		if !valid(b.LineID) || b.SubscriptionID != "" || len(b.ConditionIDs) > 0 || !simpleManual(r) || !r.Enabled || r.ID == "" || isolated.FindRuleSet(r.ID) != nil || len(r.Domains) != 0 || len(r.CIDRs) == 0 {
			return "", errScopedRules
		}
		for _, block := range r.CIDRs {
			prefix, err := netip.ParsePrefix(block)
			if err != nil || !prefix.Addr().Is4() || prefix != prefix.Masked() {
				return "", errScopedRules
			}
		}
		isolated.RuleSets = append(isolated.RuleSets, config.RuleSet{ID: r.ID, Name: "Network", Type: r.Type, Enabled: true, CIDRs: slices.Clone(r.CIDRs)})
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
		if len(row) != 2 || len(policy) >= len(sc.Bindings) {
			return "", errScopedRules
		}
		b := sc.Bindings[len(policy)]
		var blocks []string
		if json.Unmarshal(row["ip_cidr"], &blocks) != nil || !slices.Equal(blocks, p.FindRuleSet(b.RuleSetID).CIDRs) {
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
	return scopedPacketConfig(editJSON(doc), target, name)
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
