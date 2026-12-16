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

func TestLineBrowserIndirectReferences(t *testing.T) {
	lib, c := lineBrowserGroupFixture(t)
	for _, id := range []string{"p", "q"} {
		direct := c.lineUses[id]
		refs := c.lineBrowserUses(id)
		if len(refs) != len(direct)+2 || c.line(id).refs != len(direct) {
			t.Fatal(id, refs)
		}
		for i, d := range direct {
			if d != refs[i] {
				t.Fatal("direct row changed")
			}
		}
		want := "父组已选"
		if id == "q" {
			want = "未选或停用分支"
		}
		for _, r := range refs[len(direct):] {
			if !strings.Contains(r.label, want) || !strings.Contains(r.label, "F3 第") || strings.Contains(r.label, "SENSITIVE") {
				t.Fatal(r)
			}
		}
	}
	// The same scene now has a direct default and a nested mapping. The
	// parent reaches q directly and through g. Neither path adds another row.
	lib = editTestApply(t, lib, catalogEdit{op: "defaultOutlet", id: "a", previousLineID: "g", lineID: "q"})
	lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", ruleID: "one", lineID: "parent"})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	c.active = "a"
	refs := c.lineBrowserUses("q")
	if len(refs) != 5 || refs[0].kind != "default" || refs[0].owner != "a" || refs[3].owner != "a" || refs[3].index != 0 || refs[4].owner != "b" || refs[4].index != 1 {
		t.Fatal(refs)
	}
	if !strings.Contains(refs[3].label, "父组已选") || !strings.Contains(refs[4].label, "未选或停用分支") {
		t.Fatal(refs)
	}
	for n, l := range c.lines {
		if l.id == "q" {
			c.lines[n].enabled = false
		}
		if l.id == "parent" && !strings.Contains(refs[3].label, fmt.Sprintf("F3 第 %d 条", n+1)) {
			t.Fatal("wrong same-name parent")
		}
	}
	refs = c.lineBrowserUses("q")
	if len(refs) != 5 || !strings.Contains(refs[3].label, "未选或停用分支") || len(c.lineUses["q"]) != 3 {
		t.Fatal(refs)
	}
	if got := c.lineBrowserUses("direct"); len(got) != len(c.lineUses["direct"]) || got[len(got)-1].kind != "" || !strings.Contains(got[len(got)-1].label, "下载线路") {
		t.Fatal(got)
	}
	c = groupLinksFixture(t)
	if got := filterMembers(c.referenceChoices(c.lineBrowserUses("p")), "经线路组 自动组候选 River", nil, false); len(got) != 1 {
		t.Fatal(got)
	}
}

func TestLineBrowserRemoveGroup(t *testing.T) {
	lib, c := lineBrowserGroupFixture(t)
	var target memberChoice
	for _, line := range c.lineChoices() {
		if line.id == "q" {
			target = line
		}
	}
	rows, blocked := c.removalDestinations("q")
	if hits := filterMemberships(rows, "第 2 个成员"); len(hits) != 1 || hits[0].id != "g" || len(filterMemberships(rows, "group 2")) != 2 {
		t.Fatal(hits)
	}
	if len(rows) != 2 || rows[0].id != "parent" || rows[1].id != "g" || blocked["parent"] == "" || blocked["g"] != "" {
		t.Fatal(rows, blocked)
	}
	if _, _, ok := c.lineRemovalDraft(target, rows[0]); ok {
		t.Fatal("fixed member")
	}
	e, body, ok := c.lineRemovalDraft(target, rows[1])
	if !ok {
		t.Fatal("missing edit")
	}
	for _, part := range []string{"F3 第", "F5 第 2 组", "移除第 2 个成员", "固定出口不变", "关联 2 个场景"} {
		if !strings.Contains(body, part) {
			t.Fatal(body)
		}
	}
	if strings.Contains(body, "SENSITIVE") {
		t.Fatal("private label")
	}
	after, err := projectLibrary(editTestApply(t, lib, e))
	if err != nil || strings.Join(after.groups[0].members, ",") != "q,g" || strings.Join(after.groups[1].members, ",") != "p" || after.groups[1].selected != "p" || after.line("q").id != "q" || after.active != c.active || after.scene("a").defaultID != "g" {
		t.Fatal(err)
	}
	for _, bad := range []memberChoice{{id: "g", ordinal: 1}, {id: "g", ordinal: 0}, {id: "parent", ordinal: 2}} {
		if _, _, ok := c.lineRemovalDraft(target, bad); ok {
			t.Fatal("wrong group accepted")
		}
	}
	c = groupBrowserFixture(t)
	for _, line := range c.lineChoices() {
		if line.id == "q" {
			target = line
		}
	}
	rows, blocked = c.removalDestinations("q")
	if len(rows) != 2 || blocked["g"] == "" || blocked["auto"] != "" {
		t.Fatal(rows, blocked)
	}
	e, body, ok = c.lineRemovalDraft(target, rows[0])
	if !ok || !strings.Contains(body, "空组") {
		t.Fatal(body)
	}
	after, err = projectLibrary(editTestApply(t, groupBrowserLibrary(t), e))
	if err != nil || len(after.groups[1].members) != 0 || after.groups[1].automatic || !after.groups[2].followed {
		t.Fatal(err)
	}
	c.groups[1].referenced = true
	for _, r := range rows {
		if _, _, ok := c.lineRemovalDraft(target, r); ok {
			t.Fatal("protected member")
		}
	}
}

func TestLineBrowserScopedMemberships(t *testing.T) {
	c := groupBrowserFixture(t)
	rows := filterNumberedRows(c.lineChoices(), "River", nil, false)
	if len(rows) != 1 || rows[0].id != "p" {
		t.Fatal(rows)
	}
	opts := scopeGroupOptions(c.memberChoices(groupRow{}), rows)
	if len(opts.available) != 1 || opts.available[0].ordinal != rows[0].ordinal || len(opts.blocked) != 0 {
		t.Fatal(opts)
	}
	ids := chosenMembers(opts.available, map[string]bool{"p": true, "q": true})
	if len(ids) != 1 || ids[0] != "p" {
		t.Fatal(ids)
	}
	_, blocked := c.batchDestinations(ids)
	if blocked["g"] == "" || blocked["draft"] != "" {
		t.Fatal(blocked)
	}
	for _, e := range []catalogEdit{{op: "groupFromLines", name: "Filtered", lineID: "p", memberIDs: ids}, {op: "addMembers", id: "draft", memberIDs: ids}} {
		next := editTestApply(t, groupBrowserLibrary(t), e)
		editTestPreserved(t, next)
		after, err := projectLibrary(next)
		if err != nil {
			t.Fatal(err)
		}
		g := after.groups[0]
		if e.id == "" {
			g = after.groups[len(after.groups)-1]
		}
		if strings.Join(g.members, ",") != "p" || !after.groups[2].followed || strings.Join(after.groups[2].members, ",") != "p,q" {
			t.Fatal(g)
		}
	}
	for _, query := range []string{"#0", "missing", "vpn free"} {
		opts := scopeGroupOptions(c.memberChoices(groupRow{}), filterNumberedRows(c.lineChoices(), query, nil, false))
		if len(opts.available) != 0 {
			t.Fatal(query)
		}
	}
}

func TestLineBrowserVPNOrigins(t *testing.T) {
	c, lib := mappingSourceFixture(t)
	check := func(c catalog, query string, want bool) {
		t.Helper()
		rows := c.filterLines(c.lineChoices(), query)
		if want && (len(rows) != 1 || rows[0].id != "free" || rows[0] != c.lineChoices()[rows[0].ordinal-1]) || !want && len(rows) != 0 {
			t.Fatal(query, rows)
		}
	}
	check(c, "单目标=来源 协议=vpn", true)
	check(c, "单目标=映射 引用=默认", true)
	check(c, "单目标=默认", false)
	check(c, "单目标=映射 单目标=默认", false)
	check(c, "单目标=未知", false)
	direct := c.lineUses["free"]
	before := fmt.Sprint(direct)
	uses := c.lineBrowserUses("free")
	if len(uses) != 3 || !strings.Contains(uses[0].label, "单目标由 F6 第 1 条决定") || !strings.Contains(uses[1].label, "【单目标来源】") || !strings.Contains(uses[2].label, "重复引用（F6 第 1 条优先）") {
		t.Fatal(uses)
	}
	rows := c.referenceChoices(uses)
	if len(filterMembers(rows[2:], "单目标来源", nil, false)) != 0 || fmt.Sprint(direct) != before || strings.Contains(fmt.Sprint(rows), "SENSITIVE") {
		t.Fatal(rows)
	}
	lib = editTestApply(t, lib, catalogEdit{op: "defaultOutlet", id: "b", previousLineID: "direct", lineID: "free"})
	both, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	check(both, "单目标=默认 单目标=映射", true)
	found := filterMembers(both.referenceChoices(both.lineBrowserUses("free")), "单目标来源 默认线路", nil, false)
	if len(found) != 1 || found[0].id != "b" || found[0].ordinal != 4 {
		t.Fatal(found)
	}
	lib = editTestApply(t, lib, catalogEdit{op: "setBinding", id: "a", index: 0, ruleID: "one", lineID: "direct"})
	moved, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	uses = moved.lineBrowserUses("free")
	if len(uses) != 3 || !strings.Contains(uses[0].label, "F6 第 2 条") || uses[1].index != 1 || !strings.Contains(uses[1].label, "【单目标来源】") {
		t.Fatal(uses)
	}
	check(moved, "单目标=映射", true)
}
