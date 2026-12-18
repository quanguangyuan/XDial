package main

import (
	"errors"
	"net/netip"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

func TestScenarioPreview(t *testing.T) {
	lib, err := sampleLibrary()
	if err != nil {
		t.Fatal(err)
	}
	read := func(id string) string {
		t.Helper()
		c, err := projectLibrary(lib)
		if err != nil {
			t.Fatal(err)
		}
		body, err := c.scenarioPlan(lib, id, netip.Prefix{})
		if err != nil {
			t.Fatal(err)
		}
		if c.active != "office" || strings.Contains(body, ".invalid") || strings.Contains(body, "192.0.2.") {
			t.Fatal("unexpected preview state or resource text")
		}
		return body
	}
	body := read("direct-scene")
	if !strings.Contains(body, "默认出口　直连") || !strings.Contains(body, "默认解析　直连 DNS") {
		t.Fatal(body)
	}
	lib = editTestApply(t, lib, catalogEdit{op: "setBinding", id: "office", ruleID: "sites", lineID: "example-vpn"})
	lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "office", ruleID: "hosts", lineID: "direct"})
	lib = editTestApply(t, lib, catalogEdit{op: "scene", id: "office", name: "Office", lineID: "direct"})
	body = read("office")
	for _, v := range []string{"1. 域名后缀 → VPN · 示例 VPN", "2. 网段 → 直连", "域名后缀 → VPN DNS", "默认出口　直连"} {
		if !strings.Contains(body, v) {
			t.Fatal(body)
		}
	}
	lib = editTestApply(t, lib, catalogEdit{op: "bindingUp", id: "office", index: 1, ruleID: "hosts"})
	if body = read("office"); !strings.Contains(body, "1. 网段 → 直连") || !strings.Contains(body, "2. 域名后缀 → VPN") {
		t.Fatal(body)
	}
	lib = editTestApply(t, lib, catalogEdit{op: "setBinding", id: "office", index: 1, ruleID: "sites", lineID: "direct"})
	if body = read("office"); strings.Contains(body, "VPN DNS") || !strings.Contains(body, "域名后缀 → 直连") {
		t.Fatal(body)
	}
	c, _ := projectLibrary(lib)
	if _, err = c.scenarioPlan(lib+" ", "office", netip.Prefix{}); !errors.Is(err, errChanged) {
		t.Fatal("stale preview")
	}
	if _, err = c.scenarioPlan(lib, "missing", netip.Prefix{}); !errors.Is(err, errScenario) {
		t.Fatal("missing scene")
	}
}

// Overlap fixtures differ only in F6 ordering. The narrow rule uses VPN,
// the covering network blocks. The default block has no matching rule.
func labScenarioConfig(target netip.Prefix, name, mode string) (string, error) {
	cidr, ruleLine, final := "192.0.2.0/24", "direct", "vpn"
	invert := strings.HasPrefix(mode, "rule-invert-")
	switch mode {
	case "rule-invert-vpn", "rule-invert-default":
		ruleLine, final = "vpn", "direct"
		if mode == "rule-invert-default" {
			cidr += "\n" + target.String()
		}
	case "rule-invert-next":
		cidr += "\n" + netip.PrefixFrom(target.Addr(), 24).Masked().String()
	case "rule-invert-block":
	case "rule-hit":
		cidr, ruleLine, final = target.String(), "vpn", "direct"
	case "rule-miss":
	case "rule-block":
		cidr = target.String()
	case "rule-default-block":
		ruleLine, final = "vpn", "direct"
	case "rule-wide-first", "rule-host-first":
		cidr = netip.PrefixFrom(target.Addr(), 24).Masked().String()
	default:
		return "", errScenario
	}
	// Exercise the same resource creation and mapping path as F8 and F6.
	lib, err := config.NewProfileLibrary(`{"lines":[{"id":"vpn","type":"vpn","enabled":true,"vpn_server":"vpn.example.invalid"}],"scenarios":[{"id":"capture","default_line_id":"` + final + `"}],"active_scenario_id":"capture"}`)
	if err != nil {
		return "", err
	}
	lib, err = editLibrary(lib, catalogEdit{op: "manualRule", name: "Lab", networks: cidr, enabled: true, invert: invert})
	if err != nil {
		return "", err
	}
	c, err := projectLibrary(lib)
	if err != nil || len(c.rules) != 1 {
		return "", errScenario
	}
	lib, err = editLibrary(lib, catalogEdit{op: "addBinding", id: "capture", ruleID: c.rules[0].id, lineID: ruleLine})
	if err != nil {
		return "", err
	}
	if mode == "rule-wide-first" || mode == "rule-host-first" || mode == "rule-invert-next" || mode == "rule-invert-block" {
		lib, err = editLibrary(lib, catalogEdit{op: "manualRule", name: "Host", networks: target.String(), enabled: true})
		if err != nil {
			return "", err
		}
		after, e := projectLibrary(lib)
		if e != nil || len(after.rules) != 2 {
			return "", errScenario
		}
		var hostID string
		for _, r := range after.rules {
			if r.id != c.rules[0].id {
				hostID = r.id
			}
		}
		lib, err = editLibrary(lib, catalogEdit{op: "addBinding", id: "capture", ruleID: hostID, lineID: "vpn"})
		if err != nil {
			return "", err
		}
		if mode == "rule-host-first" {
			lib, err = editLibrary(lib, catalogEdit{op: "bindingUp", id: "capture", index: 1, ruleID: hostID})
			if err != nil {
				return "", err
			}
		}
	}
	raw, err := config.ProfileLibraryRuntime(lib)
	if err != nil {
		return "", err
	}
	p, err := config.ParseProfile([]byte(raw))
	if err != nil {
		return "", err
	}
	return scopedRules(p, target, name)
}
func TestLabScenarioScope(t *testing.T) {
	target := netip.MustParsePrefix("10.253.255.241/32")
	for _, mode := range []string{"rule-hit", "rule-miss", "rule-block", "rule-default-block", "rule-wide-first", "rule-host-first"} {
		cfg, err := labScenarioConfig(target, "test", mode)
		if err != nil {
			t.Fatal(mode, err)
		}
		if !strings.Contains(cfg, `"route_address":["10.253.255.241/32"]`) || !strings.Contains(cfg, `"dns_mode":"disabled"`) || strings.Count(cfg, `"action":"reject"`) != 1 || strings.Contains(cfg, `"outbound":"direct"`) {
			t.Fatal("lab isolation")
		}
	}
}
