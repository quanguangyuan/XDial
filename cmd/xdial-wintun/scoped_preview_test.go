package main

import (
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

func TestScopedPreviewLab(t *testing.T) {
	target := netip.MustParsePrefix("10.253.255.241/32")
	for _, tc := range []struct {
		mode string
		n    int
		want string
	}{
		{"rule-invert-vpn", 1, "命中第 1 条映射（排除范围外） → VPN"},
		{"rule-invert-default", 1, "第 1 条排除该目标，继续匹配\n未命中映射 → 默认直连改为阻断"},
		{"rule-invert-next", 2, "第 1 条排除该目标，继续匹配\n命中第 2 条映射 → VPN"},
		{"rule-invert-block", 2, "命中第 1 条映射（排除范围外） → 直连改为阻断"},
		{"rule-hit", 1, "命中第 1 条映射 → VPN"},
		{"rule-miss", 1, "未命中映射 → 默认 VPN"},
		{"rule-block", 1, "命中第 1 条映射 → 直连改为阻断"},
		{"rule-wide-first", 2, "命中第 1 条映射 → 直连改为阻断"},
		{"rule-host-first", 2, "命中第 1 条映射 → VPN"},
		{"rule-default-block", 1, "未命中映射 → 默认直连改为阻断"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			cfg, err := labScenarioConfig(target, "test", tc.mode)
			if err != nil {
				t.Fatal(err)
			}
			got, err := previewDecision(cfg, target, tc.n)
			if err != nil || got != tc.want {
				t.Fatal(got, err)
			}
		})
	}
}

func TestScopedPreviewLibrary(t *testing.T) {
	p := scopedFixture()
	p.RuleSets[0].CIDRs = []string{"192.0.2.0/24"}
	raw, _ := json.Marshal(p)
	lib, err := config.NewProfileLibrary(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	target := netip.MustParsePrefix("10.1.2.3/32")
	body, err := c.scenarioPlan(lib, c.active, target)
	if err != nil || !strings.Contains(body, "第 2 条映射 → VPN") || !strings.Contains(body, "完整场景") || strings.Contains(body, "10.1.2.") || strings.Contains(body, "private.example") {
		t.Fatal(body, err)
	}
	if body, err = c.scenarioPlan(lib, c.active, netip.Prefix{}); err != nil || !strings.Contains(body, "F4") {
		t.Fatal(body, err)
	}
	p.RuleSets[1].Domains = []string{"test.invalid"}
	body = scopedPreview(p, target)
	if !strings.Contains(body, "第 2 条映射含域名") || strings.Contains(body, "test.invalid") {
		t.Fatal(body)
	}
	if _, err = scopedRules(p, target, "test"); !errors.Is(err, errScopedRules) {
		t.Fatal("lost dial guard")
	}
}

func TestRouteMappingMovePriority(t *testing.T) {
	p := scopedFixture()
	p.RuleSets = append(p.RuleSets, config.RuleSet{ID: "middle", Enabled: true, Type: config.RuleSetTypeManual, CIDRs: []string{"192.0.2.0/24"}})
	p.Scenarios[0].Bindings = []config.RuleBinding{{RuleSetID: "first", LineID: "direct"}, {RuleSetID: "middle", LineID: "one"}, {RuleSetID: "second", LineID: "one"}}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := config.NewProfileLibrary(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		body := scopedPreview(editTestProfile(t, lib), netip.MustParsePrefix("10.1.2.3/32"))
		if !strings.Contains(body, "命中第 1 条映射 → "+want) {
			t.Fatal(body)
		}
	}
	check("直连改为阻断")
	lib = editTestApply(t, lib, catalogEdit{op: "moveBinding", id: "active", bindingTargets: []bindingTarget{{2, "second", "one"}, {0, "first", "direct"}}})
	check("VPN")
}
