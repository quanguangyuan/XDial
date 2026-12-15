package main

import (
	"strings"
	"testing"
)

func TestMappingBrowserIdentity(t *testing.T) {
	c := catalog{lines: []lineRow{{id: "east", name: "Shared", source: "East", kind: "vpn", enabled: true}, {id: "west", name: "Shared", source: "West", kind: "vpn", enabled: true, server: "hidden.invalid"}}}
	c.mappings = map[string]mappingRow{"s": {bindings: []bindingRow{{"r", "east", 2}, {"hidden", "east", 0}, {"r", "west", 1}}}}
	rows := c.mappingChoices("s", map[string]string{"r": "Sites · Source", "hidden": "Other"})
	hits := filterMembers(rows, "sites WEST vpn", nil, false)
	if len(hits) != 1 || hits[0].ordinal != 3 || hits[0].id != "r" || !strings.Contains(hits[0].label, "1 个条件") || len(filterMembers(rows, "hidden.invalid", nil, false)) != 0 {
		t.Fatal(hits)
	}
	if len(filterMembers(rows, "sites", nil, false)) != 2 || rows[1].ordinal != 2 {
		t.Fatal("order changed")
	}
}

func TestMappingBrowserRuleDetails(t *testing.T) {
	c := ruleUseFixture()
	headers, uses := c.mappingDetails(c.scene("a"), 2)
	text := strings.Join(headers, " ")
	for _, want := range []string{"映射 3", "选用 2 个条件", "F8 第 1 条", "2 个场景 · 3 处映射", "订阅只读"} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
	if len(uses) != 3 || uses[1].index != 2 || uses[2].owner != "b" || strings.Contains(text, "SENSITIVE") {
		t.Fatal("incorrect reference")
	}
	for _, i := range []int{-1, 3} {
		if h, u := c.mappingDetails(c.scene("a"), i); h != nil || u != nil {
			t.Fatal("bad ordinal")
		}
	}
	lib := editTestApply(t, routeFixture(t), catalogEdit{op: "manualRule", id: "one", name: "First", networks: "192.0.2.0/24 198.51.100.1", enabled: true, invert: true})
	for _, id := range []string{"one", "two"} {
		lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", ruleID: id, lineID: "g"})
	}
	projected, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"手动规则 · 已启用 · 排除匹配 · 网段 2", "远程规则 · 已启用"} {
		h, u := projected.mappingDetails(projected.scene("a"), i)
		v := strings.Join(h, " ")
		if len(u) != 1 || !strings.Contains(v, want) || strings.Contains(v, "192.0.2.") || strings.Contains(v, "SENSITIVE") || strings.Contains(v, ".invalid") {
			t.Fatal("unsafe or missing summary")
		}
	}
}
