package main

import (
	"encoding/json"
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
		body, err := c.scenarioPlan(lib, id)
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
	if _, err = c.scenarioPlan(lib+" ", "office"); !errors.Is(err, errChanged) {
		t.Fatal("stale preview")
	}
	if _, err = c.scenarioPlan(lib, "missing"); !errors.Is(err, errScenario) {
		t.Fatal("missing scene")
	}
}

// The lab sends exactly the same UDP echo in either case. For a hit only the
// explicit rule can reach VPN. For a miss only the default can reach VPN.
// Turn the alternative Direct path into a reject in this synthetic test so a
// regression cannot send the probe out on the runner's physical network.
func labScenarioConfig(target netip.Prefix, name string, hit bool) (string, error) {
	cidr, ruleLine, final := "192.0.2.0/24", "direct", "vpn"
	if hit {
		cidr, ruleLine, final = target.String(), "vpn", "direct"
	}
	// Exercise the same resource creation and mapping path as F8 and F6.
	lib, err := config.NewProfileLibrary(`{"lines":[{"id":"vpn","type":"vpn","enabled":true,"vpn_server":"vpn.example.invalid"}],"scenarios":[{"id":"capture","default_line_id":"` + final + `"}],"active_scenario_id":"capture"}`)
	if err != nil {
		return "", err
	}
	lib, err = editLibrary(lib, catalogEdit{op: "manualRule", name: "Lab", networks: cidr, enabled: true})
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
	raw, err := config.ProfileLibraryRuntime(lib)
	if err != nil {
		return "", err
	}
	p, err := config.ParseProfile([]byte(raw))
	if err != nil {
		return "", err
	}
	if _, err := config.BuildConnectionPlan(p); err != nil {
		return "", err
	}
	data, err := config.GenerateSingBoxFor(p, 0, "", config.PlatformNE, "")
	if err != nil {
		return "", err
	}
	var doc, route editObject
	var rows []editObject
	if json.Unmarshal(data, &doc) != nil || json.Unmarshal(doc["route"], &route) != nil || string(route["final"]) != string(editJSON(final)) || json.Unmarshal(route["rules"], &rows) != nil {
		return "", errScenario
	}
	count := 0
	for _, row := range rows {
		if row["outbound"] == nil {
			continue
		}
		count++
		var blocks []string
		if string(row["outbound"]) != string(editJSON(ruleLine)) || json.Unmarshal(row["ip_cidr"], &blocks) != nil || len(blocks) != 1 || blocks[0] != cidr {
			return "", errScenario
		}
		if !hit {
			delete(row, "outbound")
			row["action"] = editJSON("reject")
		}
	}
	if count != 1 {
		return "", errScenario
	}
	if hit {
		rows = append(rows, editObject{"network": editJSON([]string{"tcp", "udp"}), "action": editJSON("reject")})
	}
	route["rules"] = editJSON(rows)
	doc["route"] = editJSON(route)
	return scopedPacketConfig(editJSON(doc), target, name)
}
func TestLabScenarioScope(t *testing.T) {
	target := netip.MustParsePrefix("10.253.255.241/32")
	for _, hit := range []bool{true, false} {
		cfg, err := labScenarioConfig(target, "test", hit)
		if err != nil {
			t.Fatal(hit, err)
		}
		if !strings.Contains(cfg, `"route_address":["10.253.255.241/32"]`) || !strings.Contains(cfg, `"dns_mode":"disabled"`) || strings.Count(cfg, `"action":"reject"`) != 1 || strings.Contains(cfg, `"outbound":"direct"`) {
			t.Fatal("lab isolation")
		}
	}
}
