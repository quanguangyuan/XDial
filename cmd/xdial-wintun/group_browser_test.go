package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func groupBrowserLibrary(t *testing.T) string {
	t.Helper()
	lib := strings.Replace(routeFixture(t), `"profiles":[`, `"groupSources":{"g":{"profileID":"local","followsMembers":true,"sourceMembers":["p","q"]}},"profiles":[`, 1)
	lib = strings.Replace(lib, `"name":"Local"`, `"name":"North","source":{"url":"https://source.invalid/SENSITIVE"}`, 1)
	lib = strings.Replace(lib, `"id":"p","type"`, `"id":"p","name":"River","type"`, 1)
	lib = strings.Replace(lib, `"groups":[`, `"groups":[{"id":"draft","name":"group","enabled":true,"type":"selector","group_members":[]},{"id":"auto","name":"group","enabled":true,"type":"urltest","group_members":["q"]},`, 1)
	return lib
}

func groupBrowserFixture(t *testing.T) catalog {
	t.Helper()
	c, err := projectLibrary(groupBrowserLibrary(t))
	if err != nil || len(c.groups) != 3 {
		t.Fatal("projection", err)
	}
	return c
}

func TestGroupBrowser(t *testing.T) {
	c := groupBrowserFixture(t)
	rows := c.groupChoices()
	if strings.Contains(fmt.Sprint(rows), "SENSITIVE") || c.line("draft").source != "" || c.line("g").source != "North" || !c.groups[2].followed {
		t.Fatal("source projection")
	}
	for query, want := range map[string]string{"GROUP north 订阅": "g", "固定 rIVer": "g", "自动选择": "auto", "空组": "draft"} {
		got := filterMembers(rows, query, nil, false)
		if len(got) != 1 || got[0].id != want || c.groups[got[0].ordinal-1].id != want {
			t.Fatalf("%s: %v", query, got)
		}
	}
	for _, choices := range [][]memberChoice{c.lineChoices(), c.outletChoices(""), c.memberChoices(c.groups[0]).available} {
		hits := filterMembers(choices, "group north", nil, false)
		if len(hits) != 1 || hits[0].id != "g" {
			t.Fatal(hits)
		}
	}
}

func TestGroupBrowserMemberDestinations(t *testing.T) {
	c := groupBrowserFixture(t)
	// Exercise an automatic ancestor with a nested selector and an unselected branch.
	c.groups = append(c.groups, groupRow{id: "inner", members: []string{"q"}}, groupRow{id: "parent", members: []string{"inner", "direct"}})
	c.lines = append(c.lines, lineRow{id: "inner", kind: "selector", enabled: true}, lineRow{id: "parent", kind: "selector", enabled: true})
	c.groups[1].members = append(c.groups[1].members, "inner")
	for _, l := range c.lines {
		rows, blocked := c.memberDestinations(l)
		if len(rows) != len(c.groups) || strings.Contains(fmt.Sprint(rows), "SENSITIVE") {
			t.Fatal("invalid projection")
		}
		for _, g := range c.groups {
			allowed := false
			for _, candidate := range c.memberChoices(g).available {
				if candidate.id == l.id {
					allowed = true
				}
			}
			if allowed != (blocked[g.id] == "") {
				t.Fatalf("F3 and F5 differ for %s in %s", l.id, g.id)
			}
		}
	}
	_, blocked := c.memberDestinations(c.line("direct"))
	if blocked["inner"] == "" || blocked["auto"] == "" || blocked["draft"] != "" || blocked["g"] == "" {
		t.Fatal("ancestor or subscription")
	}
	_, blocked = c.memberDestinations(c.line("parent"))
	if blocked["inner"] == "" || blocked["auto"] == "" {
		t.Fatal("cycle or direct subgroup")
	}
}

func TestGroupBrowserAppendSelection(t *testing.T) {
	lib := editTestApply(t, routeFixture(t), catalogEdit{op: "group", name: "New"})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	id := c.groups[len(c.groups)-1].id
	for _, line := range []string{"p", "q"} {
		_, blocked := c.memberDestinations(c.line(line))
		if blocked[id] != "" {
			t.Fatal("valid member blocked")
		}
		e := catalogEdit{op: "addMember", id: id, lineID: line}
		lib = editTestApply(t, lib, e)
		editTestReject(t, lib, e)
		after, err := projectLibrary(lib)
		if err != nil || after.active != c.active || after.automatic != c.automatic || after.line(line).refs != c.line(line).refs+1 || after.groups[len(after.groups)-1].selected != "p" {
			t.Fatal("wrong selection")
		}
		c = after
	}
	editTestPreserved(t, lib)
}

func TestGroupBrowserFixedChoice(t *testing.T) {
	lib := strings.Replace(routeFixture(t), `"group_url":`, `"group_interval":"5m","group_url":`, 1)
	lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g"})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	var target memberChoice
	for _, r := range c.lineChoices() {
		if r.id == "q" {
			target = r
		}
	}
	rows, blocked := c.fixedDestinations("q")
	if len(rows) != 1 || len(blocked) != 0 {
		t.Fatal("wrong group")
	}
	e, body, ok := c.fixedOutletDraft(target, rows[0])
	if !ok || !strings.Contains(body, "从自动选择改为固定出口") || !strings.Contains(body, "第 2 个成员") || strings.Contains(body, "SENSITIVE") {
		t.Fatal(body)
	}
	out := editTestApply(t, lib, e)
	editTestPreserved(t, out)
	after, err := projectLibrary(out)
	if err != nil || after.active != c.active || after.automatic != c.automatic || after.groups[0].automatic || after.groups[0].selected != "q" || strings.Join(after.groups[0].members, ",") != "p,q" || after.groups[0].interval != "5m" || !after.groups[0].customURL || !strings.Contains(out, "SENSITIVE") {
		t.Fatal("group changed")
	}
	if _, _, ok := after.fixedOutletDraft(target, rows[0]); ok {
		t.Fatal("redundant write")
	}
	_, blocked = after.fixedDestinations("q")
	if blocked["g"] == "" {
		t.Fatal("already fixed")
	}
	target.ordinal = 0
	if _, _, ok := c.fixedOutletDraft(target, rows[0]); ok {
		t.Fatal("stale line")
	}
}

func TestGroupBrowserModeReview(t *testing.T) {
	lib := strings.Replace(routeFixture(t), `"group_url":`, `"group_interval":"5m","group_default":"q","group_url":`, 1)
	lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", ruleID: "one", lineID: "g"})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	e, body, ok := c.groupOutletDraft("g", "")
	if !ok || strings.Contains(body, "SENSITIVE") {
		t.Fatal("review")
	}
	for _, text := range []string{"第 2 个成员", "清除原固定出口", "2 个成员", "1 处直接引用", "5m", "自定义地址（已隐藏）"} {
		if !strings.Contains(body, text) {
			t.Fatal(body)
		}
	}
	out := editTestApply(t, lib, e)
	editTestPreserved(t, out)
	after, err := projectLibrary(out)
	if err != nil {
		t.Fatal(err)
	}
	g := after.groups[0]
	if !g.automatic || g.selected != "" || strings.Join(g.members, ",") != "p,q" || !g.customURL || g.interval != "5m" || after.active != c.active || after.automatic != c.automatic || len(after.lineUses["g"]) != 1 {
		t.Fatal("mode transition")
	}
	if _, _, ok := after.groupOutletDraft("g", ""); ok {
		t.Fatal("automatic again")
	}
	e, body, ok = after.groupOutletDraft("g", "p")
	if !ok || !strings.Contains(body, "从自动选择改为固定出口") || !strings.Contains(body, "第 1 个成员") {
		t.Fatal(body)
	}
	if editTestProfile(t, editTestApply(t, out, e)).FindLine("g").GroupDefault != "p" {
		t.Fatal("fixed choice")
	}
}

func TestGroupBrowserBlockedMode(t *testing.T) {
	c := groupBrowserFixture(t)
	for _, pair := range [][2]string{{"draft", ""}, {"auto", ""}, {"g", "p"}, {"g", "off"}, {"missing", ""}, {"g", "missing"}} {
		if _, _, ok := c.groupOutletDraft(pair[0], pair[1]); ok {
			t.Fatal(pair)
		}
	}
	if _, body, ok := c.groupOutletDraft("g", ""); !ok || !strings.Contains(body, "第 3 组") || !strings.Contains(body, "River") || strings.Contains(body, "SENSITIVE") {
		t.Fatal("subscription override")
	}
	c.groups[0].members = []string{"p", "direct"}
	c.groups[2].members = append(c.groups[2].members, "draft")
	for _, id := range []string{"g", "draft"} {
		if _, _, ok := c.groupOutletDraft(id, ""); ok {
			t.Fatal("direct", id)
		}
	}
}

func TestGroupBrowserCopyMembers(t *testing.T) {
	lib := strings.Replace(routeFixture(t), `"groups":[`, `"groups":[{"id":"src","name":"Source","type":"selector","enabled":true,"group_members":["q","p","direct"]},{"id":"empty","type":"selector","enabled":true,"group_members":[]},{"id":"auto","type":"urltest","enabled":true,"group_members":["p"]},`, 1)
	lib = strings.Replace(lib, `"profiles":[`, `"groupSources":{"src":{"profileID":"local","followsMembers":true,"sourceMembers":["q","p","direct"]}},"profiles":[`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	src := c.groups[0]
	if !src.followed {
		t.Fatal("expected read-only source")
	}
	for i, tc := range []struct {
		order, selected, note string
		duplicates, blocked   int
	}{
		{"q,p,direct", "q", "首个新成员", 0, 0}, {"p,q", "", "保留自动选择", 1, 2}, {"p,q,direct", "p", "保留固定出口", 2, 2},
	} {
		to := c.groups[i+1]
		opts, duplicates := c.copyChoices(src, to, i+2)
		if duplicates != tc.duplicates || len(opts.blocked) != tc.blocked {
			t.Fatal(to.id, opts)
		}
		ids := chosenMembers(opts.available, map[string]bool{"direct": true, "p": true, "q": true})
		body := c.copyReview(src, to, opts, duplicates, ids)
		if !strings.Contains(body, tc.note) || strings.Contains(body, "SENSITIVE") || !strings.Contains(body, fmt.Sprintf("%d 项重复", tc.duplicates)) {
			t.Fatal(body)
		}
		text := editTestApply(t, lib, catalogEdit{op: "addMembers", id: to.id, memberIDs: ids})
		editTestPreserved(t, text)
		after, err := projectLibrary(text)
		if err != nil {
			t.Fatal(err)
		}
		g := after.groups[i+1]
		if strings.Join(g.members, ",") != tc.order || g.selected != tc.selected || g.automatic != to.automatic || g.customURL != to.customURL || !after.groups[0].followed || strings.Join(after.groups[0].members, ",") != "q,p,direct" || after.active != c.active || after.automatic != c.automatic {
			t.Fatal(to.id)
		}
		if more, n := after.copyChoices(after.groups[0], g, i+2); len(more.available) != 0 || n != tc.duplicates+len(ids) {
			t.Fatal("repeat")
		}
	}
	for _, pair := range [][2]int{{1, 1}, {1, 0}} {
		if x, _ := c.copyChoices(c.groups[pair[0]], c.groups[pair[1]], pair[1]+1); len(x.available) != 0 {
			t.Fatal("invalid target")
		}
	}
	src.members = []string{"auto", "src", "direct", "q"}
	c.groups[0] = src
	opts, _ := c.copyChoices(src, c.groups[2], 3)
	if len(opts.available) != 1 || opts.available[0].ordinal != 4 || len(opts.blocked) != 3 {
		t.Fatal("self or indirect direct", opts)
	}
}

func TestGroupBrowserSceneOutlet(t *testing.T) {
	lib := editTestApply(t, interleavedFixture(t), catalogEdit{op: "defaultOutlet", id: "b", lineID: "free", previousLineID: "direct"})
	for _, automatic := range []bool{false, true} {
		data := lib
		mode := "固定出口 · F3"
		if automatic {
			data = editTestApply(t, data, catalogEdit{op: "chooseMember", id: "g"})
			mode = "自动选择 · 未测速"
		}
		c, err := projectLibrary(data)
		if err != nil {
			t.Fatal(err)
		}
		target, ok := c.groupOutletChoice("g")
		if !ok || c.lines[target.ordinal-1].id != "g" {
			t.Fatal("original number")
		}
		e, body, ok := c.sceneOutletChange("b", target.id)
		if !ok || !strings.Contains(body, mode) || !strings.Contains(body, "F5 第 1 组") || !strings.Contains(body, "F2 第 2 项") || strings.Contains(body, "SENSITIVE") {
			t.Fatal(body)
		}
		if preview, ok := c.vpnPreview(e); !ok || !strings.Contains(preview, "保存后无可拨 VPN") {
			t.Fatal(preview)
		}
		out := editTestApply(t, data, e)
		editTestPreserved(t, out)
		after, err := projectLibrary(out)
		if err != nil {
			t.Fatal(err)
		}
		if after.scene("b").defaultID != "g" || after.scene("b").vpnID != "" || after.active != c.active || after.automatic != c.automatic || !after.mappings["b"].interleaved || !slices.Equal(after.mappings["b"].bindings, c.mappings["b"].bindings) || after.groups[0].automatic != automatic || after.groups[0].selected != c.groups[0].selected || after.line("g").refs != c.line("g").refs+1 {
			t.Fatal("unexpected changes")
		}
		if _, _, ok := after.sceneOutletChange("b", "g"); ok {
			t.Fatal("redundant change")
		}
		c.lines[target.ordinal-1].enabled = false
		if _, ok := c.groupOutletChoice("g"); ok {
			t.Fatal("disabled group")
		}
	}
	c := groupBrowserFixture(t)
	for _, id := range []string{"p", "draft", "missing"} {
		if _, ok := c.groupOutletChoice(id); ok {
			t.Fatal(id)
		}
	}
	for _, id := range []string{"g", "auto"} {
		r, ok := c.groupOutletChoice(id)
		if !ok || c.lines[r.ordinal-1].id != id {
			t.Fatal("duplicate name")
		}
	}
}

// Keep scene A on the read-only source and give B an editable local owner.
func groupLocalSceneFixture(t *testing.T) (string, catalog) {
	t.Helper()
	lib := strings.Replace(groupBrowserLibrary(t), `"profiles":[`, `"profiles":[{"id":"west","name":"West","profile":{"profile_id":"west","lines":[]}},`, 1)
	lib = strings.Replace(lib, `"b":"local"`, `"b":"west"`, 1)
	c, err := projectLibrary(lib)
	if err != nil || len(c.groups) != 3 || !c.groups[2].followed || !c.mappings["a"].remote || c.mappings["b"].remote {
		t.Fatal("wrong scene ownership", err)
	}
	return lib, c
}

func TestGroupBrowserLocalSceneOwner(t *testing.T) {
	lib, c := groupLocalSceneFixture(t)
	if _, _, ok := c.sceneOutletChange("a", "g"); ok {
		t.Fatal("remote scene editable")
	}
	e, body, ok := c.sceneOutletChange("b", "g")
	if !ok || !strings.Contains(body, "River") || !strings.Contains(body, "F5 第 3 组") || e.previousLineID != "direct" {
		t.Fatal(body)
	}
	after, err := projectLibrary(editTestApply(t, lib, e))
	if err != nil || after.scene("b").defaultID != "g" || !after.groups[2].followed || after.scene("a").defaultID != "direct" {
		t.Fatal("local binding", err)
	}
}

func TestGroupBrowserSceneImpact(t *testing.T) {
	_, c := groupLocalSceneFixture(t)
	for _, g := range []groupRow{{id: "fixed", selected: "g", members: []string{"g"}}, {id: "maybe", automatic: true, members: []string{"fixed"}}, {id: "hidden", selected: "q", members: []string{"q", "maybe"}}, {id: "offParent", selected: "g", members: []string{"g"}}} {
		c.groups = append(c.groups, g)
		c.lines = append(c.lines, lineRow{id: g.id, enabled: g.id != "offParent"})
	}
	c.scenes = []sceneRow{{id: "a", name: "Same", defaultID: "fixed"}, {id: "b", name: "Same", defaultID: "maybe"}, {id: "c", name: "Hidden", defaultID: "hidden"}, {id: "d", name: "Off", defaultID: "offParent"}, {id: "e", name: "Other", defaultID: "p"}, {id: "f", name: "Direct", defaultID: "g"}}
	c.active = "f"
	c.mappings["f"] = mappingRow{bindings: []bindingRow{{line: "fixed"}, {line: "maybe"}, {line: "g"}}}
	c.mappings["b"] = mappingRow{bindings: []bindingRow{{line: "hidden"}}}
	text := c.groupSceneImpact("g")
	for _, part := range []string{"关联 5 个场景", "当前 · F2 第 6 项 · Direct · 直接引用", "父组已选", "自动组候选", "Hidden · 未选或停用分支", "Off · 未选或停用分支"} {
		if !strings.Contains(text, part) {
			t.Fatal(text)
		}
	}
	if strings.Contains(text, "Other") || strings.Contains(text, "SENSITIVE") || strings.Count(text, "Direct") != 1 {
		t.Fatal(text)
	}
	c.mappings["e"] = mappingRow{bindings: []bindingRow{{line: "g"}}}
	for _, member := range []string{"", "q"} {
		_, body, ok := c.groupOutletDraft("g", member)
		if !ok || !strings.Contains(body, "另有 1 个场景") || !strings.Contains(body, "当前 · F2 第 6 项") || !strings.Contains(body, "关联 6 个场景") {
			t.Fatal(body)
		}
	}
	if !strings.Contains(c.groupSceneImpact("draft"), "没有场景") {
		t.Fatal("unreferenced")
	}
}

func memberImpactFixture(t *testing.T) catalog {
	t.Helper()
	lib := editTestApply(t, routeFixture(t), catalogEdit{op: "defaultOutlet", id: "a", previousLineID: "direct", lineID: "g"})
	c, err := projectLibrary(lib)
	if err != nil || len(c.groups) != 1 || !c.groups[0].referenced || c.groups[0].selected != "p" || len(c.memberChoices(c.groups[0]).available) == 0 {
		t.Fatal("group fixture", err)
	}
	return c
}

func TestGroupBrowserMemberImpact(t *testing.T) {
	c := memberImpactFixture(t)
	g := c.groups[0]
	all := []memberChoice{{"p", "First", 1}, {"q", "Second", 2}}
	check := func(body string, parts ...string) {
		t.Helper()
		if strings.Contains(body, "SENSITIVE") {
			t.Fatal("exposed private configuration")
		}
		for _, part := range parts {
			if !strings.Contains(body, part) {
				t.Fatal(part, body)
			}
		}
	}
	check(c.memberChangeImpact(g, []string{"p"}, true), "固定出口将同步", "F2 第 1 项", "直接引用")
	check(c.memberChangeImpact(g, []string{"q"}, true), "备用成员", "固定出口不变")
	check(c.removalConfirmation(g, all, []string{"q"}), "备用成员", "固定出口不变", "2. Second", "移除 1 项，保留 1 项", "F2 第 1 项")
	g.automatic = true
	check(c.removalConfirmation(g, all, []string{"p"}), "自动候选", "不启动测速", "F2 第 1 项")
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	g = c.groups[0]
	g.automatic = true
	check(c.removalConfirmation(g, all, []string{"p", "q"}), "空组", "没有场景", "保留 0 项")
}

func groupLinksFixture(t *testing.T) catalog {
	t.Helper()
	c := memberImpactFixture(t)
	c.groups = append(c.groups, groupRow{id: "parent", selected: "g", members: []string{"g"}}, groupRow{id: "auto", automatic: true, members: []string{"parent"}}, groupRow{id: "idle", selected: "p", members: []string{"p", "auto"}})
	for _, id := range []string{"parent", "auto", "idle"} {
		c.lines = append(c.lines, lineRow{id: id, name: id, enabled: true})
	}
	c.active = "last"
	c.rules = []ruleRow{{id: "rule", label: "River"}}
	c.scenes = nil
	for _, id := range []string{"a", "b", "c", "d", "e", "last"} {
		c.scenes = append(c.scenes, sceneRow{id: id, name: "Same", defaultID: "parent"})
	}
	c.mappings["last"] = mappingRow{remote: true, source: "West", bindings: []bindingRow{{rule: "rule", line: "p"}, {rule: "rule", line: "auto"}, {rule: "rule", line: "idle"}, {rule: "rule", line: "g"}}}
	return c
}

func TestGroupBrowserSceneLinks(t *testing.T) {
	c := groupLinksFixture(t)
	uses := c.groupSceneUses("g")
	if len(uses) != 9 || len(c.groupSceneUses("absent")) != 0 || !strings.Contains(c.groupSceneImpact("g"), "另有 1 个场景") {
		t.Fatal(uses)
	}
	for i, part := range []string{"父组已选", "自动组候选", "未选或停用分支", "直接引用"} {
		u := uses[i]
		if u.owner != "last" || !strings.Contains(u.label, part) || !strings.Contains(u.label, "F2 第 6 项") {
			t.Fatal(u)
		}
		if i == 0 && (u.kind != "default" || u.index != -1) || i > 0 && (u.kind != "mapping" || u.index != i) {
			t.Fatal(u)
		}
	}
	rows := c.referenceChoices(uses)
	for _, r := range rows {
		if strings.Contains(r.label, "SENSITIVE") {
			t.Fatal("private data in reference")
		}
	}
	matches := filterMembers(rows, "west River 未选 订阅只读", nil, false)
	if len(matches) != 1 || uses[matches[0].ordinal-1].index != 2 || !strings.Contains(matches[0].label, "映射 3") {
		t.Fatal(matches)
	}
	if uses[8].owner != "e" || !strings.Contains(uses[8].label, "F2 第 5 项") {
		t.Fatal(uses[8])
	}
}

func TestGroupBrowserReplacementDraft(t *testing.T) {
	lib, c := lineBrowserGroupFixture(t)
	choice := func(c catalog, id string) memberChoice {
		for _, r := range c.lineChoices() {
			if r.id == id {
				return r
			}
		}
		t.Fatal(id)
		return memberChoice{}
	}
	for i, part := range []string{"固定出口将同步", "备用成员"} {
		e, body, ok := c.memberReplacementDraft(c.groups[1], i, choice(c, "direct"))
		if !ok || !strings.Contains(body, part) || !strings.Contains(body, "F5 第 2 组") || !strings.Contains(body, "F2 第 1 项") || strings.Contains(body, "SENSITIVE") {
			t.Fatal(body)
		}
		after, err := projectLibrary(editTestApply(t, lib, e))
		if err != nil {
			t.Fatal(err)
		}
		g := after.groups[1]
		if g.members[i] != "direct" || g.members[1-i] != c.groups[1].members[1-i] || g.selected != g.members[0] || after.scene("a").defaultID != "g" {
			t.Fatal(g)
		}
	}
	for _, id := range []string{"parent", "g", "p", "q", "free", "off"} {
		if _, _, ok := c.memberReplacementDraft(c.groups[1], 0, choice(c, id)); ok {
			t.Fatal(id)
		}
	}
	c = groupBrowserFixture(t)
	for i, g := range c.groups {
		if _, _, ok := c.memberReplacementDraft(g, 0, choice(c, "direct")); ok {
			t.Fatal(i)
		}
	}
	e, body, ok := c.memberReplacementDraft(c.groups[1], 0, choice(c, "p"))
	if !ok || !strings.Contains(body, "保留自动选择") {
		t.Fatal(body)
	}
	after, err := projectLibrary(editTestApply(t, groupBrowserLibrary(t), e))
	if err != nil || !after.groups[1].automatic || !slices.Equal(after.groups[1].members, []string{"p"}) {
		t.Fatal(err)
	}
}

func TestLineBrowserBatchAppend(t *testing.T) {
	lib := groupBrowserLibrary(t)
	c := groupBrowserFixture(t)
	ids := []string{"p", "q"}
	rows, blocked := c.batchDestinations(ids)
	if len(rows) != 3 || blocked["draft"] != "" || blocked["auto"] != "已是成员" || blocked["g"] != "订阅成员只读" {
		t.Fatal(blocked)
	}
	body := c.batchAppendReview(c.groups[0], 1, c.lineChoices(), ids)
	if !strings.Contains(body, "首个新成员") || !strings.Contains(body, "合计 2 项") || strings.Contains(body, "SENSITIVE") {
		t.Fatal(body)
	}
	after, err := projectLibrary(editTestApply(t, lib, catalogEdit{op: "addMembers", id: "draft", memberIDs: ids}))
	if err != nil || after.groups[0].selected != "p" || !slices.Equal(after.groups[0].members, ids) || !after.groups[1].automatic || after.active != c.active {
		t.Fatal(err)
	}
	for _, bad := range [][]string{{"p", "p"}, {"p", "missing"}, {"p", "free"}, {"p", "draft"}} {
		rows, blocked = c.batchDestinations(bad)
		if len(rows) > 0 && blocked["draft"] == "" {
			t.Fatal(bad)
		}
		editTestReject(t, lib, catalogEdit{op: "addMembers", id: "draft", memberIDs: bad})
	}
	_, blocked = c.batchDestinations([]string{"p", "direct"})
	if blocked["auto"] == "" || blocked["draft"] != "" {
		t.Fatal(blocked)
	}
	_, c = lineBrowserGroupFixture(t)
	_, blocked = c.batchDestinations([]string{"direct", "parent"})
	if !strings.Contains(blocked["g"], "循环") {
		t.Fatal(blocked)
	}
	// A batch is allowed precisely when F5 would accept every selected row.
	for _, a := range c.memberChoices(groupRow{}).available {
		for _, b := range c.memberChoices(groupRow{}).available {
			if a.id == b.id {
				continue
			}
			_, blocked = c.batchDestinations([]string{a.id, b.id})
			for _, g := range c.groups {
				n := 0
				for _, r := range c.memberChoices(g).available {
					if r.id == a.id || r.id == b.id {
						n++
					}
				}
				if (n == 2) != (blocked[g.id] == "") {
					t.Fatal(a.id, b.id, g.id)
				}
			}
		}
	}
}

func TestGroupBrowserAppendReview(t *testing.T) {
	c := memberImpactFixture(t)
	g := c.groups[0]
	choices := c.memberChoices(g)
	ids := []string{"direct"}
	text := c.batchAppendReview(g, 1, choices.available, ids)
	for _, part := range []string{"F5 第 1 组", "按 F3 原顺序追加 1 项", "合计 3 项", "保留固定出口", "F2 第 1 项", "直接引用", "确认全部加入"} {
		if !strings.Contains(text, part) {
			t.Fatal(text)
		}
	}
	if strings.Contains(text, "SENSITIVE") {
		t.Fatal("private data in member review")
	}
	g.automatic = true
	if note := c.appendImpact(g, ids); !strings.Contains(note, "保留自动选择") || !strings.Contains(note, "F2 第 1 项") {
		t.Fatal(note)
	}
	c = groupBrowserFixture(t)
	g = c.groups[0]
	rows := c.memberChoices(g).available
	ids = []string{"p", "q"}
	text = c.batchAppendReview(g, 1, rows, ids)
	if !strings.Contains(text, "首个新成员将成为固定出口 · River") || !strings.Contains(text, "没有场景") || strings.Contains(text, "SENSITIVE") {
		t.Fatal(text)
	}
	after, err := projectLibrary(editTestApply(t, groupBrowserLibrary(t), catalogEdit{op: "addMembers", id: g.id, memberIDs: ids}))
	if err != nil || !slices.Equal(after.groups[0].members, ids) || after.groups[0].selected != "p" || after.active != c.active {
		t.Fatal(err)
	}
}

func transferFixture(t *testing.T) (string, catalog) {
	t.Helper()
	lib := strings.Replace(routeFixture(t), `"groups":[`, `"groups":[{"id":"src","name":"Same","type":"selector","enabled":true,"group_members":["direct","q","p"]},{"id":"empty","name":"Same","type":"selector","enabled":true,"group_members":[]},`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	return lib, c
}

func TestGroupBrowserTransferMembers(t *testing.T) {
	lib, c := transferFixture(t)
	from, to := c.groups[0], c.groups[1]
	opts, _ := c.copyChoices(from, to, 2)
	opts = transferChoices(from, opts)
	if len(opts.blocked) != 1 || opts.blocked[0].id != "direct" || len(opts.available) != 2 {
		t.Fatal(opts)
	}
	ids := []string{"q", "p"}
	body := c.transferReview(from, to, opts, ids)
	for _, part := range []string{"第 1 组", "第 2 组", "源组保留 1 项", "目标组合计 2 项", "固定出口不变", "首个新成员"} {
		if !strings.Contains(body, part) {
			t.Fatal(body)
		}
	}
	e := catalogEdit{op: "transferMembers", id: "src", targetGroupID: "empty", memberIDs: ids}
	next := editTestApply(t, lib, e)
	editTestPreserved(t, next)
	after, err := projectLibrary(next)
	if err != nil || !slices.Equal(after.groups[0].members, []string{"direct"}) || !slices.Equal(after.groups[1].members, ids) || after.groups[1].selected != "q" || after.active != c.active {
		t.Fatal(err)
	}
	editTestReject(t, next, e)
	for _, dest := range []string{"src", "g", "missing", "direct", ""} {
		bad := e
		bad.targetGroupID = dest
		editTestReject(t, lib, bad)
	}
	for _, badIDs := range [][]string{{"p", "q"}, {"direct"}, {"q", "q"}, {"missing"}, nil} {
		bad := e
		bad.memberIDs = badIDs
		editTestReject(t, lib, bad)
	}
	lib = groupBrowserLibrary(t)
	e.id = "auto"
	e.targetGroupID = "draft"
	e.memberIDs = []string{"q"}
	after, err = projectLibrary(editTestApply(t, lib, e))
	if err != nil || after.groups[1].automatic || len(after.groups[1].members) != 0 || after.groups[0].selected != "q" {
		t.Fatal(err)
	}
	e.id = "g"
	editTestReject(t, lib, e)
	e.id = "auto"
	e.targetGroupID = "g"
	editTestReject(t, lib, e)
}

func TestGroupBrowserReorder(t *testing.T) {
	all := []string{"a", "b", "c", "d", "e"}
	for _, tc := range []struct {
		ids    []string
		before string
		index  int
		want   string
	}{
		{[]string{"b", "d"}, "a", 0, "bdace"}, {[]string{"b", "d"}, "c", 2, "abdce"}, {[]string{"a", "d"}, "", -1, "bcead"}, {[]string{"b", "d"}, "b", 1, ""}, {[]string{"d", "b"}, "a", 0, ""}, {[]string{"b", "b"}, "", -1, ""}, {[]string{"a"}, "c", 1, ""}, {[]string{"a"}, "b", 1, ""}, {[]string{"a"}, "", 0, ""}, {[]string{"e"}, "", -1, ""},
	} {
		got, ok := reorderMembers(all, tc.ids, tc.before, tc.index)
		if ok != (tc.want != "") || strings.Join(got, "") != tc.want || strings.Join(all, "") != "abcde" {
			t.Fatal(tc, got)
		}
	}
	lib, _ := transferFixture(t)
	e := catalogEdit{op: "moveMembers", id: "src", memberIDs: []string{"direct", "p"}, toIndex: 1, toMember: "q"}
	next := editTestApply(t, lib, e)
	editTestPreserved(t, next)
	g := editTestProfile(t, next).FindLine("src")
	if g.GroupDefault != "" || strings.Join(g.GroupMembers, ",") != "direct,p,q" {
		t.Fatal("unexpected implicit choice")
	}
	editTestReject(t, next, e)
	e.toMember = ""
	e.toIndex = -1
	next = editTestApply(t, lib, e)
	g = editTestProfile(t, next).FindLine("src")
	if g.GroupDefault != "direct" || strings.Join(g.GroupMembers, ",") != "q,direct,p" {
		t.Fatal("lost implicit choice")
	}
	e.id = "g"
	e.memberIDs = []string{"p"}
	editTestReject(t, groupBrowserLibrary(t), e)
	auto := editTestApply(t, routeFixture(t), catalogEdit{op: "chooseMember", id: "g"})
	c, err := projectLibrary(editTestApply(t, auto, e))
	if err != nil || !c.groups[0].automatic || !slices.Equal(c.groups[0].members, []string{"q", "p"}) {
		t.Fatal(err)
	}
}
