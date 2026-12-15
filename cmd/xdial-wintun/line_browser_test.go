package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

func TestLineBrowserReferences(t *testing.T) {
	lib := strings.Replace(routeFixture(t), "\"profiles\":[", "\"profiles\":["+editRemote+",", 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	for id, expected := range map[string]string{"free": "订阅 1", "other": "映射 1", "p": "固定出口", "q": "成员 2"} {
		if c.line(id).refs != 1 || !strings.Contains(fmt.Sprint(c.lineUses[id]), expected) {
			t.Fatal(id, c.lineUses[id])
		}
	}
	if len(c.lineUses["direct"]) != 3 || strings.Contains(fmt.Sprint(c.lineUses), "SENSITIVE") {
		t.Fatal("expected two defaults and one URL rule, labels only")
	}
	if len(filterMembers(c.lineChoices(), "one.invalid", nil, false)) != 0 {
		t.Fatal("matched endpoint")
	}
	p := config.Profile{RuleSets: []config.RuleSet{{ID: "r", Name: "Root", Conditions: []config.RuleSet{{Type: config.RuleSetTypeURL, URL: "https://test.invalid/SENSITIVE", FetchLineID: "nested"}}}}}
	uses := lineReferences(&p, nil)
	if len(uses) != 1 || len(uses["nested"]) != 1 || uses["nested"][0].label != "规则 1 · Root · 条件 1 · 下载线路" {
		t.Fatal(uses)
	}
}

func TestLineBrowserFilteredIdentity(t *testing.T) {
	c := catalog{lines: []lineRow{{id: "east", kind: config.LineTypeVPN, source: "East", name: "Same", enabled: true}, {id: "west", kind: config.LineTypeVPN, name: "Same", source: "West", enabled: true}}}
	rows := filterMembers(c.lineChoices(), "WEST  same vpn", nil, false)
	if len(rows) != 1 || rows[0].id != "west" || rows[0].ordinal != 2 || c.latencyScope(rows).connection != 1 || c.latencyScope(c.lineChoices()).connection != 2 {
		t.Fatal(rows)
	}
}

func TestLineBrowserOutletChoices(t *testing.T) {
	c := catalog{lines: []lineRow{
		{id: "off", kind: config.LineTypeVPN, name: "Disabled"},
		{id: "east", kind: config.LineTypeVPN, name: "Same", source: "East", enabled: true, server: "hidden.invalid"},
		{id: "empty", enabled: true, emptyGroup: true},
		{id: "west", kind: config.LineTypeVPN, name: "Same", source: "West", enabled: true},
	}}
	rows := c.outletChoices("")
	if len(rows) != 2 || rows[0].ordinal != 2 || rows[1].ordinal != 4 || strings.Contains(fmt.Sprint(rows), "hidden.invalid") {
		t.Fatal(rows)
	}
	if hits := filterMembers(rows, "WEST vpn", nil, false); len(hits) != 1 || hits[0].id != "west" {
		t.Fatal(hits)
	}
	if kept := c.outletChoices("off"); len(kept) != 3 || kept[0].id != "off" {
		t.Fatal(kept)
	}
}

func lineBrowserGroupFixture(t *testing.T) (string, catalog) {
	t.Helper()
	lib := strings.Replace(routeFixture(t), "\"groups\":[", "\"groups\":[{\"id\":\"parent\",\"name\":\"group\",\"enabled\":true,\"type\":\"selector\",\"group_members\":[\"q\",\"g\"]},", 1)
	lib = editTestApply(t, lib, catalogEdit{op: "scene", id: "a", name: "A", lineID: "g"})
	lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "b", lineID: "g", ruleID: "one"})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	return lib, c
}

func TestLineBrowserGroupJump(t *testing.T) {
	lib, c := lineBrowserGroupFixture(t)
	refs := c.lineUses["g"]
	if len(refs) != 3 || c.line("g").refs != 3 || !c.groups[1].referenced {
		t.Fatal(refs)
	}
	for i, want := range []lineUse{{"", "default", "a", -1}, {"", "mapping", "b", 1}, {"", "group", "parent", 1}} {
		got := refs[i]
		got.label = ""
		if got != want {
			t.Fatal(i, got)
		}
	}
	if !strings.Contains(refs[2].label, "线路组 1") || strings.Contains(refs[2].label, "固定出口") || strings.Contains(fmt.Sprint(refs), "SENSITIVE") {
		t.Fatal(refs)
	}
	editTestReject(t, lib, catalogEdit{op: "removeGroup", id: "g"})
	lib = editTestApply(t, lib, catalogEdit{op: "removeBinding", id: refs[1].owner, index: refs[1].index, ruleID: "one"})
	lib = editTestApply(t, lib, catalogEdit{op: "removeMember", id: refs[2].owner, lineID: "g"})
	editTestReject(t, lib, catalogEdit{op: "removeGroup", id: "g"})
	lib = editTestApply(t, lib, catalogEdit{op: "scene", id: refs[0].owner, name: "A", lineID: "direct"})
	lib = editTestApply(t, lib, catalogEdit{op: "removeGroup", id: "g"})
	after, err := projectLibrary(lib)
	if err != nil || len(after.groups) != 1 || after.groups[0].id != "parent" || after.active != c.active || after.automatic != c.automatic {
		t.Fatal("changed wrong resource", err)
	}
}
