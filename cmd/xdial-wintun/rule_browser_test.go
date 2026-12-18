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

func ruleUseFixture() catalog {
	c := ruleBrowserFixture()
	c.active = "a"
	c.scenes = []sceneRow{{id: "a", name: "Same"}, {id: "b", name: "Same"}}
	c.lines = []lineRow{{id: "p", name: "Shared", source: "West", enabled: true, server: "SENSITIVE.invalid"}, {id: "q", name: "Shared", source: "East", enabled: true}}
	c.mappings["a"] = mappingRow{remote: true, source: "Alpha", bindings: []bindingRow{{"east", "p", 1}, {"west", "q", 0}, {"east", "q", 2}}}
	c.mappings["b"] = mappingRow{source: "Beta", bindings: []bindingRow{{"east", "q", 0}}}
	return c
}

func TestRuleBrowserReferences(t *testing.T) {
	c := ruleUseFixture()
	uses := c.ruleUses("east")
	if len(uses) != 3 || uses[0].owner != "a" || uses[0].index != 0 || uses[1].owner != "a" || uses[1].index != 2 || uses[2].owner != "b" || uses[2].index != 0 || len(c.ruleUses("unused")) != 0 {
		t.Fatal(uses)
	}
	rows := c.referenceChoices(uses)
	if strings.Contains(fmt.Sprint(rows), "SENSITIVE") || !strings.Contains(rows[1].label, "订阅只读") || !strings.Contains(rows[1].label, "2 个条件") {
		t.Fatal("reference projection")
	}
	for query, want := range map[string]int{"same west": 0, "alpha EAST": 1, "映射 3": 1, "beta shared": 2} {
		hits := filterMembers(rows, query, nil, false)
		if len(hits) != 1 || hits[0].ordinal != want+1 {
			t.Fatal(query, hits)
		}
		use := uses[hits[0].ordinal-1]
		if c.mappings[use.owner].bindings[use.index].rule != "east" {
			t.Fatal("lost binding")
		}
	}
	if c.active != "a" || len(filterMembers(rows, "sensitive", nil, false)) != 0 {
		t.Fatal("unsafe lookup")
	}
}

func TestRuleBrowserOriginalNumbers(t *testing.T) {
	all := ruleBrowserFixture().ruleChoices("a")
	for _, tc := range []struct {
		query            string
		mapping, limited bool
		want             string
	}{
		{"#3,1", false, false, "east off"}, {"＃2，3 shared", true, true, "west"}, {"第 3 条 west", false, true, "off"}, {"#2", false, true, ""}, {"#1,0", false, false, ""}, {"#2 east", false, false, ""},
	} {
		var got []string
		for _, v := range filterRules(all, tc.query, tc.mapping, tc.limited) {
			got = append(got, v.rule.id)
		}
		if strings.Join(got, " ") != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestRuleBrowserAppendFromRule(t *testing.T) {
	lib := routeFixture(t)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	if c.ruleBindingBlock("b", "r") == "" || c.ruleBindingBlock("missing", "one") == "" || c.ruleBindingBlock("b", "one") != "" {
		t.Fatal("eligibility")
	}
	for _, m := range []mappingRow{{remote: true}, {interleaved: true}} {
		c.mappings["a"] = m
		if c.ruleBindingBlock("a", "one") == "" {
			t.Fatal("read only")
		}
	}
	e, body, ok := c.singleOutletDraft(catalogEdit{op: "addBinding", id: "b", ruleID: "one"}, nil, c.lineChoices()[0])
	if !ok || !strings.Contains(body, "映射 2") || strings.Contains(body, "SENSITIVE") {
		t.Fatal(body)
	}
	next := editTestApply(t, lib, e)
	after, err := projectLibrary(next)
	if err != nil {
		t.Fatal(err)
	}
	b := after.mappings["b"].bindings
	if len(b) != 2 || b[0].rule != "r" || b[1].rule != "one" || after.active != c.active || after.automatic != c.automatic {
		t.Fatal(b)
	}
	editTestReject(t, next, e)
	editTestPreserved(t, next)
}
