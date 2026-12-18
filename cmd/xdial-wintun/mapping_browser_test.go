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

func TestMappingBrowserOutletDetails(t *testing.T) {
	lib, c := lineBrowserGroupFixture(t)
	h, uses := c.outletDetails(c.scene("b"), 1)
	text := strings.Join(h, " ")
	if len(uses) != 3 || uses[2].kind != "group" || uses[2].owner != "parent" || !strings.Contains(text, "映射 2") || !strings.Contains(text, "trojan") || strings.Contains(text, "vmess") || strings.Contains(text, "SENSITIVE") {
		t.Fatal("wrong implicit selection or reference owner")
	}
	for _, j := range []int{-1, 2} {
		if h, u := c.outletDetails(c.scene("b"), j); h != nil || u != nil {
			t.Fatal("invalid position")
		}
	}
	lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "parent", lineID: "g"})
	lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", ruleID: "one", lineID: "parent"})
	read := func() string {
		t.Helper()
		current, e := projectLibrary(lib)
		if e != nil {
			t.Fatal(e)
		}
		headers, refs := current.outletDetails(current.scene("a"), 0)
		if len(refs) != 1 || refs[0].owner != "a" || refs[0].index != 0 || current.active != c.active {
			t.Fatal("lost original reference")
		}
		return strings.Join(headers, " ")
	}
	lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g", lineID: "q"})
	if v := read(); strings.Count(v, "线路组 →") != 2 || !strings.Contains(v, "vmess") || strings.Contains(v, "trojan") {
		t.Fatal(v)
	}
	lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g"})
	if v := read(); !strings.Contains(v, "自动组") || strings.Contains(v, "目标 →") || strings.Contains(v, ".invalid") {
		t.Fatal(v)
	}
	lib = editTestApply(t, lib, catalogEdit{op: "setBinding", id: "a", ruleID: "one", lineID: "free"})
	if v := read(); !strings.Contains(v, "需连接") || strings.Contains(v, ".invalid") {
		t.Fatal(v)
	}
}

func TestMappingBrowserPriorityReview(t *testing.T) {
	all := []memberChoice{{"r", "A", 1}, {"x", "Hidden", 2}, {"r", "B", 3}, {"r", "C", 4}, {"x", "Other", 5}, {"r", "D", 6}}
	for _, test := range []struct {
		from, to int
		want     []string
	}{
		{0, 2, []string{"提前 2 条，后移 0 条", "原第 2 条 → 第 1 条 · Hidden", "原第 3 条 → 第 2 条 · B"}},
		{3, 1, []string{"提前 0 条，后移 2 条", "原第 2 条 → 第 3 条 · Hidden", "原第 3 条 → 第 4 条 · B"}},
		{0, 5, []string{"跨过 5 条", "另有 2 条未列出"}},
	} {
		got := mappingMoveReview(all, test.from, test.to)
		for _, part := range test.want {
			if !strings.Contains(got, part) {
				t.Fatal(got)
			}
		}
	}
	// Move the first and last mappings together, between B and C.
	order := []bindingTarget{{index: 1}, {index: 2}, {index: 0}, {index: 5}, {index: 3}, {index: 4}}
	got := mappingCrossings(all, order, map[int]bool{0: true, 5: true})
	for _, part := range []string{"跨过 4 条映射（提前 2 条，后移 2 条）", "原第 2 条 → 第 1 条 · Hidden", "原第 3 条 → 第 2 条 · B", "原第 4 条 → 第 5 条 · C", "原第 5 条 → 第 6 条 · Other"} {
		if !strings.Contains(got, part) {
			t.Fatal(got)
		}
	}
	if strings.Contains(got, "原第 1 条") || strings.Contains(got, "原第 6 条") || mappingMoveReview(all, -1, 0) != "" || mappingMoveReview(all, 2, 2) != "" {
		t.Fatal(got)
	}
}

func TestMappingBrowserOriginalPosition(t *testing.T) {
	rows := []memberChoice{{"r", "East #3 · 3 个条件", 1}, {"r", "West · 1 个条件", 3}, {"x", "West · 3 个条件", 13}}
	for _, test := range []struct {
		query string
		want  []int
	}{
		{"#3", []int{3}}, {"第 3 条 WEST", []int{3}}, {"第3条", []int{3}}, {"＃13，1,1", []int{1, 13}}, {"#1,3 west", []int{3}}, {"#3 east", nil}, {"#2", nil}, {"#1,0", nil}, {"#1,", nil}, {"#1,invalid", nil}, {"#-3", nil}, {"#99999999999999999999999", nil}, {"3", []int{1, 13}}, {"", []int{1, 3, 13}},
	} {
		got := filterNumberedRows(rows, test.query, nil, false)
		if len(got) != len(test.want) {
			t.Fatal(test.query, got)
		}
		for i, n := range test.want {
			if got[i].ordinal != n {
				t.Fatal(test.query, got)
			}
		}
	}
	if got := filterNumberedRows(rows, "#1,3,13", map[string]bool{"x": true}, true); len(got) != 1 || got[0].ordinal != 13 {
		t.Fatal(got)
	}
	if got := filterMembers(rows, "#3", nil, false); len(got) != 1 || got[0].ordinal != 1 {
		t.Fatal("unrelated picker changed", got)
	}
}

func TestMappingBrowserSingleOutletDraft(t *testing.T) {
	for _, tc := range []struct {
		lib      string
		original catalogEdit
		target   string
		want     string
	}{
		{routeFixture(t), catalogEdit{op: "addBinding", id: "a", ruleID: "one"}, "free", "映射 1"},
		{routeFixture(t), catalogEdit{op: "defaultOutlet", id: "a", lineID: "direct"}, "free", "原默认出口"},
		{interleavedFixture(t), catalogEdit{op: "setBinding", id: "b", index: 1, ruleID: "r", lineID: "other"}, "direct", "2. Second"},
	} {
		c, err := projectLibrary(tc.lib)
		if err != nil {
			t.Fatal(err)
		}
		original := tc.original
		all := c.mappingChoices(original.id, map[string]string{"one": "First", "r": "Second"})
		var target memberChoice
		for _, o := range c.outletChoices("") {
			if o.id == tc.target {
				target = o
			}
		}
		e, body, ok := c.singleOutletDraft(original, all, target)
		if !ok || !strings.Contains(body, tc.want) || strings.Contains(body, ".invalid") {
			t.Fatal(body)
		}
		vpn, ok := c.proposedVPN(e)
		if !ok {
			t.Fatal(e)
		}
		next := editTestApply(t, tc.lib, e)
		after, err := projectLibrary(next)
		if err != nil || after.scene(original.id).vpnID != vpn || after.active != c.active {
			t.Fatal("preview mismatch", err)
		}
		if _, _, ok := after.singleOutletDraft(original, all, target); ok {
			t.Fatal("stale or duplicate edit")
		}
		if e.op == "setBindings" && (!after.mappings[original.id].interleaved || !strings.Contains(next, `"condition_ids":["first","last"]`)) {
			t.Fatal("lost match order or conditions")
		}
	}
}

func TestMappingBrowserStructuredFilters(t *testing.T) {
	c := ruleUseFixture()
	all := c.mappingChoices("a", map[string]string{"east": "Same", "west": "Same"})
	for query, want := range map[string]int{
		"规则=#1 出口=#2 条件=有 same": 3, "条件=2": 3, "#1,2 规则=#1 条件=有": 1, "出口=#2 条件=无": 2, "规则=#2 条件=0": 2, "条件=1": 1,
		"#3,0 条件=2": 0, "规则=#0": 0, "规则=": 0, "出口=#3": 0, "条件=-1": 0, "条件=有 条件=无": 0, "规则=#1 SENSITIVE": 0,
	} {
		rows := c.filterMappings("a", all, query)
		if want == 0 && len(rows) == 0 {
			continue
		}
		if len(rows) != 1 || rows[0].ordinal != want {
			t.Fatal(query, rows)
		}
	}
	if got := c.filterMappings("a", all, "规则=#1"); len(got) != 2 || got[0].ordinal != 1 || got[1].ordinal != 3 {
		t.Fatal(got)
	}
	if got := c.filterMappings("b", all, "条件=有"); len(got) != 0 {
		t.Fatal(got)
	}
	m := c.mappings["a"]
	m.remote = false
	c.mappings["a"] = m
	eligible := c.differentMappings("a", "p", all)
	if got := c.filterMappings("a", eligible, "规则=#1"); len(got) != 1 || got[0].ordinal != 3 {
		t.Fatal(got)
	}
}

func TestMappingBrowserScopedSave(t *testing.T) {
	lib := routeFixture(t)
	for _, id := range []string{"one", "two"} {
		lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "b", ruleID: id, lineID: "free"})
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	all := c.mappingChoices("b", nil)
	scope := c.filterMappings("b", all, "#1,3")
	if len(c.filterMappings("b", scope, "#2")) != 0 {
		t.Fatal("search escaped selection")
	}
	var targets []bindingTarget
	for _, row := range c.filterMappings("b", scope, "") {
		i := row.ordinal - 1
		b := c.mappings["b"].bindings[i]
		targets = append(targets, bindingTarget{i, b.rule, b.line})
	}
	if len(targets) != 2 {
		t.Fatal(targets)
	}
	for _, op := range []string{"removeBindings", "setBindings"} {
		e := catalogEdit{op: op, id: "b", bindingTargets: targets}
		if op == "setBindings" {
			e.lineID = "g"
		}
		after, err := projectLibrary(editTestApply(t, lib, e))
		if err != nil {
			t.Fatal(err)
		}
		rows := after.mappings["b"].bindings
		kept := c.mappings["b"].bindings[1]
		if op == "removeBindings" {
			if len(rows) != 1 || rows[0] != kept {
				t.Fatal(rows)
			}
		} else if len(rows) != 3 || rows[1] != kept || rows[0].line != "g" || rows[2].line != "g" {
			t.Fatal(rows)
		}
	}
}

func TestMappingBrowserReorderScope(t *testing.T) {
	c := ruleUseFixture()
	all := c.mappingChoices("a", nil)
	keyed := []memberChoice{{"1", "A", 1}, {"2", "B", 2}, {"3", "C", 3}}
	scope := c.filterMappings("a", all, "规则=#1")
	movable := mappingReorderScope(all, keyed, scope)
	if len(movable) != 2 || movable[0].id != "1" || movable[1].id != "3" {
		t.Fatal(movable)
	}
	ids := chosenMembers(movable, map[string]bool{"1": true, "2": true, "3": true})
	next, ok := reorderMembers([]string{"1", "2", "3"}, ids, "2", 1)
	if !ok || strings.Join(next, ",") != "1,3,2" {
		t.Fatal(next)
	}
	for _, bad := range [][]memberChoice{nil, {all[0], all[0]}, {all[2], all[0]}, {{"east", "wrong", 1}}, {{"east", "", 4}}, {{"east", "", 0}}} {
		if got := mappingReorderScope(all, keyed, bad); len(got) > 0 {
			t.Fatal(got)
		}
	}
}

func TestMappingBrowserPositionFilters(t *testing.T) {
	c := ruleUseFixture()
	all := c.mappingChoices("a", nil)
	filter := c.mappingPositionFilter("a", all)
	keyed := []memberChoice{{"1", "A", 1}, {"2", "B", 2}, {"3", "C", 3}}
	got := filter(keyed, "规则=#1 条件=有", map[string]bool{"3": true}, true)
	if len(got) != 1 || got[0] != keyed[2] {
		t.Fatal(got)
	}
	if got := filter(keyed[:2], "规则=#1 出口=#2", nil, false); len(got) != 0 {
		t.Fatal(got)
	}
	if got := filter(all, "#2,3 出口=#2 条件=无", nil, false); len(got) != 1 || got[0] != all[1] {
		t.Fatal(got)
	}
	if got := filter(keyed, "#0 条件=有", nil, false); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestMappingBrowserResourceNumbers(t *testing.T) {
	c := ruleUseFixture()
	labels := map[string]string{"east": "Same", "west": "Same"}
	rows := c.mappingChoices("a", labels)
	for i, want := range []string{"F8 #1 · 1 个条件 → F3 #1", "F8 #2 → F3 #2", "F8 #1 · 2 个条件 → F3 #2"} {
		if !strings.Contains(rows[i].label, want) || strings.Contains(rows[i].label, "SENSITIVE") {
			t.Fatal(rows[i])
		}
	}
	if got := c.filterMappings("a", rows, "规则=#1 出口=#2"); len(got) != 1 || got[0] != rows[2] {
		t.Fatal(got)
	}
	m := c.mappings["a"]
	m.remote = false
	c.mappings["a"] = m
	_, body, ok := c.replacementDraft("a", rows, c.lineChoices()[0], []bindingTarget{{2, "east", "q"}})
	if !ok || !strings.Contains(body, "改用 F3 #1") || !strings.Contains(body, "3. Same · F8 #1 · 2 个条件 → F3 #2") {
		t.Fatal(body)
	}
}

func mappingSourceFixture(t *testing.T) (catalog, string) {
	t.Helper()
	lib := editTestApply(t, routeFixture(t), catalogEdit{op: "defaultOutlet", id: "a", previousLineID: "direct", lineID: "free"})
	for _, rule := range []string{"one", "two"} {
		lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", ruleID: rule, lineID: "free"})
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	return c, lib
}

func TestMappingBrowserVPNSourceFilter(t *testing.T) {
	c, lib := mappingSourceFixture(t)
	all := c.mappingChoices("a", nil)
	for query, want := range map[string]int{"单目标=来源": 1, "单目标=可拨 规则=#1": 1, "单目标=重复": 2, "#2 单目标=来源": 0, "单目标=不可拨": 0, "单目标=未知": 0, "单目标=来源 单目标=重复": 0} {
		got := c.filterMappings("a", all, query)
		if want == 0 && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].ordinal != want {
			t.Fatal(query, got)
		}
	}
	if rows := c.filterMappings("a", all[1:], "单目标=来源"); len(rows) != 0 {
		t.Fatal(rows)
	}
	for i, l := range c.lines {
		if l.id == "free" {
			c.lines[i].insecure = true
		}
	}
	if rows := c.filterMappings("a", all, "单目标=不可拨"); len(rows) != 1 || rows[0].ordinal != 1 {
		t.Fatal(rows)
	}
	for _, rule := range []string{"one", "two"} {
		lib = editTestApply(t, lib, catalogEdit{op: "removeBinding", id: "a", index: 0, ruleID: rule, lineID: "free"})
		after, err := projectLibrary(lib)
		if err != nil {
			t.Fatal(err)
		}
		v := after.savedVPN(after.scene("a"))
		if v.lineID != "free" {
			t.Fatal(v)
		}
		if rule == "one" && (v.mapping != 1 || v.ruleID != "two") {
			t.Fatal(v)
		}
		if rule == "two" && (v.mapping != 0 || after.vpnOrigin(v) != "默认出口") {
			t.Fatal(v)
		}
	}
	if rows := c.filterMappings("b", c.mappingChoices("b", nil), "单目标=来源"); len(rows) != 0 {
		t.Fatal(rows)
	}
}
