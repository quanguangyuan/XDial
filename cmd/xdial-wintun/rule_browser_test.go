package main

import (
	"fmt"
	"strings"
	"testing"
)

func ruleBrowserFixture() catalog {
	var c catalog
	c.rules = []ruleRow{
		{id: "east", label: "Shared · East", enabled: true, refs: 2},
		{id: "west", label: "Shared · West", enabled: true, refs: 1},
		{id: "off", label: "Shared · West · 已停用"},
		{id: "unused", label: "Other · Local", enabled: true, editable: true},
	}
	c.mappings = map[string]mappingRow{
		"a": {bindings: []bindingRow{{rule: "east"}, {rule: "east"}}},
		"b": {bindings: []bindingRow{{rule: "west"}}},
	}
	return c
}
func TestRuleBrowserScope(t *testing.T) {
	c := ruleBrowserFixture()
	all := c.ruleChoices("a")
	if all[0].available() || all[2].available() || !strings.Contains(all[0].title(true), "已绑定到第 1 条映射") {
		t.Fatal(all)
	}
	visible := filterRules(all, "WEST  shared", true, true)
	if len(visible) != 1 || visible[0].rule.id != "west" || visible[0].ordinal != 2 {
		t.Fatal(visible)
	}
	if len(filterRules(all, "west", true, false)) != 2 || len(filterRules(all, "missing", true, false)) != 0 {
		t.Fatal("wrong search scope")
	}
	if rows := filterRules(c.ruleChoices("b"), "Shared", true, true); len(rows) != 1 || rows[0].rule.id != "east" {
		t.Fatal(rows)
	}
	if rows := filterRules(c.ruleChoices(""), "", false, true); len(rows) != 2 || rows[0].rule.id != "off" || rows[1].rule.id != "unused" {
		t.Fatal(rows)
	}
}
func TestRuleBrowserProjection(t *testing.T) {
	lib := routeFixture(t)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	choices := c.ruleChoices("a")
	if len(filterRules(choices, "local", true, true)) != 2 || len(filterRules(choices, "SENSITIVE", true, false)) != 0 || strings.Contains(fmt.Sprint(choices), "test.invalid") {
		t.Fatal("source or URL projection")
	}
	next := editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", ruleID: "two", lineID: "direct"})
	updated, err := projectLibrary(next)
	if err != nil || updated.active != c.active || len(filterRules(updated.ruleChoices("a"), "", true, true)) != 1 || len(filterRules(updated.ruleChoices("b"), "", true, true)) != 2 {
		t.Fatal("wrong updated rule scope", err)
	}
}
