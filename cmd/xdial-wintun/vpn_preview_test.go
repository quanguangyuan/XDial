package main

import (
	"strings"
	"testing"
)

func TestMappingBrowserVPNPreview(t *testing.T) {
	lib := strings.Replace(routeFixture(t), "\"lines\":[", "\"lines\":[{\"id\":\"second\",\"name\":\"Free\",\"enabled\":true,\"type\":\"vpn\",\"vpn_server\":\"hidden.invalid\"},", 1)
	check := func(e catalogEdit, want, status string) {
		t.Helper()
		c, err := projectLibrary(lib)
		if err != nil {
			t.Fatal(err)
		}
		before := c.scene(e.id).vpnID
		got, ok := c.proposedVPN(e)
		if !ok || got != want {
			t.Fatal(e.op, got, want)
		}
		text, ok := c.vpnPreview(e)
		if !ok || !strings.Contains(text, status) || strings.Contains(text, ".invalid") || strings.Contains(text, "SENSITIVE") {
			t.Fatal(text)
		}
		if before != "" && want != "" && before != want && strings.Count(text, "F3 第") != 2 {
			t.Fatal("ambiguous labels")
		}
		lib = editTestApply(t, lib, e)
		after, err := projectLibrary(lib)
		if err != nil || after.scene(e.id).vpnID != got || after.active != c.active || after.automatic != c.automatic || before != c.scene(e.id).vpnID {
			t.Fatal("preview differs from save")
		}
	}
	check(catalogEdit{op: "defaultOutlet", id: "a", previousLineID: "direct", lineID: "free"}, "free", "将改变")
	check(catalogEdit{op: "addBinding", id: "a", lineID: "second", ruleID: "one"}, "second", "将改变")
	check(catalogEdit{op: "defaultOutlet", id: "a", previousLineID: "free", lineID: "g"}, "second", "保持不变")
	check(catalogEdit{op: "addBinding", id: "a", lineID: "free", ruleID: "two"}, "second", "保持不变")
	check(catalogEdit{op: "setBinding", id: "a", ruleID: "one", lineID: "direct"}, "free", "将改变")
	check(catalogEdit{op: "setBindings", id: "a", lineID: "g", bindingTargets: []bindingTarget{{0, "one", "direct"}, {1, "two", "free"}}}, "", "无可拨 VPN")
	check(catalogEdit{op: "addBindings", id: "b", lineID: "second", ruleIDs: []string{"two", "one"}}, "second", "将改变")
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []catalogEdit{{op: "setBinding", id: "a", index: -1, lineID: "free"}, {op: "defaultOutlet", id: "a", previousLineID: "free", lineID: "second"}, {op: "setBindings", id: "a", bindingTargets: []bindingTarget{{0, "one", "direct"}}, lineID: "free"}, {op: "addBinding", id: "b", lineID: "off"}} {
		if _, ok := c.vpnPreview(e); ok {
			t.Fatal("invalid preview")
		}
	}
}
