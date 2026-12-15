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

func TestLineBrowserSceneOutlet(t *testing.T) {
	lib, c := routingSceneFixture(t)
	for _, id := range []string{"direct", "off", "missing"} {
		if _, _, ok := c.sceneOutletChange("b", id); ok {
			t.Fatal(id)
		}
	}
	e, body, ok := c.sceneOutletChange("b", "free")
	if !ok || !strings.Contains(body, "F2 第 2 项") || !strings.Contains(body, "West") || strings.Count(body, "F3 第") != 2 || strings.Contains(body, ".invalid") {
		t.Fatal(body)
	}
	vpn, ok := c.proposedVPN(e)
	if !ok || vpn != "free" {
		t.Fatal("wrong preview")
	}
	out := editTestApply(t, lib, e)
	editTestPreserved(t, out)
	editTestReject(t, out, e)
	after, err := projectLibrary(out)
	if err != nil || after.scene("a").defaultID != "direct" || after.scene("b").defaultID != "free" || after.scene("b").vpnID != vpn || after.active != "a" || !after.automatic || after.mappings["b"].bindings[0].line != "other" {
		t.Fatal("wrong scene")
	}
	c.scenes[1].subscriptionDefault = true
	if _, _, ok := c.sceneOutletChange("b", "free"); ok {
		t.Fatal("subscription default")
	}
	c.scenes[1].subscriptionDefault = false
	m := c.mappings["b"]
	m.remote = true
	c.mappings["b"] = m
	if _, _, ok := c.sceneOutletChange("b", "free"); ok {
		t.Fatal("remote scene")
	}
	src := editTestApply(t, routeFixture(t), catalogEdit{op: "addBinding", id: "a", lineID: "free", ruleID: "one"})
	c, err = projectLibrary(src)
	if err != nil {
		t.Fatal(err)
	}
	e, _, ok = c.sceneOutletChange("a", "g")
	if !ok {
		t.Fatal("group blocked")
	}
	vpn, ok = c.proposedVPN(e)
	if !ok || vpn != "free" {
		t.Fatal("mapping lost priority")
	}
	after, err = projectLibrary(editTestApply(t, src, e))
	if err != nil || after.scene("a").defaultID != "g" || after.selected().id != vpn || !after.automatic {
		t.Fatal("selection changed")
	}
}

func TestLineBrowserMappingDraft(t *testing.T) {
	lib := routeFixture(t)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	target := filterMembers(c.lineChoices(), "free vpn", nil, false)[0]
	e, body, ok := c.mappingBatchDraft("b", target, []string{"two", "one"})
	if !ok || strings.Join(e.ruleIDs, ",") != "one,two" || !strings.Contains(body, "映射 2 · 规则 1") || !strings.Contains(body, "映射 3 · 规则 2") || strings.Contains(body, ".invalid") || strings.Contains(body, "SENSITIVE") {
		t.Fatal(body)
	}
	vpn, ok := c.proposedVPN(e)
	if !ok || vpn != "free" {
		t.Fatal("preview")
	}
	out := editTestApply(t, lib, e)
	editTestPreserved(t, out)
	editTestReject(t, out, e)
	after, err := projectLibrary(out)
	if err != nil || after.active != c.active || !after.automatic || after.scene("b").defaultID != "direct" || after.scene("b").vpnID != vpn {
		t.Fatal("wrong scene")
	}
	rows := after.mappings["b"].bindings
	if len(rows) != 3 || rows[0].line != "other" || rows[1].rule != "one" || rows[2].rule != "two" || rows[1].line != "free" || rows[2].line != "free" {
		t.Fatal("wrong order")
	}
	for _, ids := range [][]string{nil, {"one", "one"}, {"r"}, {"missing"}} {
		if _, _, ok := c.mappingBatchDraft("b", target, ids); ok {
			t.Fatal("invalid mapping")
		}
	}
	if _, _, ok := after.mappingBatchDraft("b", target, e.ruleIDs); ok {
		t.Fatal("already bound")
	}
	for _, m := range []mappingRow{{interleaved: true}, {remote: true}} {
		c.mappings["b"] = m
		if _, _, ok := c.mappingBatchDraft("b", target, e.ruleIDs); ok {
			t.Fatal("read-only")
		}
	}
}

func TestLineBrowserReplaceInterleaved(t *testing.T) {
	lib := interleavedFixture(t)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	all := c.mappingChoices("b", map[string]string{"one": "First", "r": "Second"})
	target := filterMembers(c.lineChoices(), "direct", nil, false)[0]
	visible := c.differentMappings("b", target.id, all)
	if len(visible) != 1 || visible[0].ordinal != 2 {
		t.Fatal("wrong numbering")
	}
	first, second := bindingTarget{0, "one", "direct"}, bindingTarget{1, "r", "other"}
	e, body, ok := c.replacementDraft("b", all, target, []bindingTarget{first, second})
	if !ok || len(e.bindingTargets) != 1 || e.bindingTargets[0] != second || !strings.Contains(body, "2. Second") || strings.Contains(body, "First") {
		t.Fatal(body)
	}
	next := editTestApply(t, lib, e)
	editTestPreserved(t, next)
	editTestReject(t, next, e)
	after, err := projectLibrary(next)
	if err != nil || after.active != c.active || !after.automatic || !after.mappings["b"].interleaved || len(after.differentMappings("b", target.id, all)) != 0 || !strings.Contains(next, `"match_order":["last","one","first"]`) || !strings.Contains(next, `"condition_ids":["first","last"]`) {
		t.Fatal("interleaved order or conditions changed")
	}
	for _, bad := range []bindingTarget{first, {1, "r", "direct"}, {2, "r", "other"}} {
		if _, _, ok := c.replacementDraft("b", all, target, []bindingTarget{bad}); ok {
			t.Fatal("stale or unchanged")
		}
	}
	m := c.mappings["b"]
	m.remote = true
	c.mappings["b"] = m
	if _, _, ok := c.replacementDraft("b", all, target, []bindingTarget{second}); ok {
		t.Fatal("subscription edit")
	}
}
