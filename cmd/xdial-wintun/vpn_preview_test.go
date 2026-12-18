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

func TestMappingBrowserVPNOrder(t *testing.T) {
	lib := strings.Replace(routeFixture(t), `"lines":[`, `"lines":[{"id":"second","enabled":true,"type":"vpn","vpn_server":"second.invalid"},{"id":"fallback","enabled":true,"type":"vpn","vpn_server":"fallback.invalid"},`, 1)
	lib = strings.Replace(lib, `"id":"r","type":"manual","enabled":false`, `"id":"r","type":"manual","enabled":true`, 1)
	first, second, last := bindingTarget{0, "one", "free"}, bindingTarget{1, "two", "second"}, bindingTarget{2, "r", "direct"}
	for _, b := range []bindingTarget{first, second, last} {
		lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", ruleID: b.rule, lineID: b.line})
	}
	check := func(src string, e catalogEdit, want string) {
		t.Helper()
		c, err := projectLibrary(src)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := c.proposedVPN(e)
		if !ok || got != want {
			t.Fatalf("%s: got %q, valid %t, want %q", e.op, got, ok, want)
		}
		rows := c.mappings["a"].bindings
		if len(rows) != 3 || rows[0].line != "free" || rows[1].line != "second" || rows[2].line != "direct" {
			t.Fatal("preview reordered source")
		}
		next, err := projectLibrary(editTestApply(t, src, e))
		if err != nil || next.scene("a").vpnID != got {
			t.Fatal(e.op, "preview differs from save", err)
		}
	}
	check(lib, catalogEdit{op: "bindingDown", id: "a", index: 0, ruleID: "one", lineID: "free"}, "second")
	check(lib, catalogEdit{op: "bindingUp", id: "a", index: 1, ruleID: "two", lineID: "second"}, "second")
	check(lib, catalogEdit{op: "moveBinding", id: "a", bindingTargets: []bindingTarget{first, last}}, "second")
	check(lib, catalogEdit{op: "moveBinding", id: "a", bindingTargets: []bindingTarget{last, first}}, "free")
	remove := catalogEdit{op: "removeBinding", id: "a", ruleID: "one", lineID: "free"}
	check(lib, remove, "second")
	batch := catalogEdit{op: "removeBindings", id: "a", bindingTargets: []bindingTarget{second, first}}
	check(lib, batch, "")
	fallback := editTestApply(t, lib, catalogEdit{op: "defaultOutlet", id: "a", previousLineID: "direct", lineID: "fallback"})
	check(fallback, batch, "fallback")
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []catalogEdit{
		{op: "bindingUp", id: "a", ruleID: "one", lineID: "free"},
		{op: "removeBinding", id: "a", index: 3, ruleID: "one", lineID: "free"},
		{op: "removeBinding", id: "a", ruleID: "one", lineID: "second"},
		{op: "removeBindings", id: "a", bindingTargets: []bindingTarget{second, second}},
		{op: "moveBinding", id: "a", bindingTargets: []bindingTarget{first, {2, "r", "free"}}},
	} {
		if _, ok := c.vpnPreview(e); ok {
			t.Fatal("invalid preview", e.op)
		}
	}
	m := c.mappings["a"]
	m.interleaved = true
	c.mappings["a"] = m
	if _, ok := c.vpnPreview(batch); ok {
		t.Fatal("interleaved deletion preview")
	}
}

func TestSceneBrowserVPNPreview(t *testing.T) {
	lib := routeFixture(t)
	check := func(line, want string) {
		t.Helper()
		c, err := projectLibrary(lib)
		if err != nil {
			t.Fatal(err)
		}
		e := catalogEdit{op: "scene", id: "b", name: "Office", previousLineID: c.scene("b").defaultID, lineID: line}
		f6 := e
		f6.op = "defaultOutlet"
		body, ok := c.vpnPreview(e)
		other, valid := c.vpnPreview(f6)
		if !ok || !valid || body != other || strings.Contains(body, ".invalid") {
			t.Fatal("F2 and F6 preview mismatch")
		}
		lib = editTestApply(t, lib, e)
		editTestPreserved(t, lib)
		after, err := projectLibrary(lib)
		sc := after.scene("b")
		if err != nil || sc.name != "Office" || sc.defaultID != line || sc.vpnID != want || after.active != c.active || after.automatic != c.automatic {
			t.Fatal("wrong scene after save")
		}
		if _, ok := after.vpnPreview(e); ok {
			t.Fatal("stale preview")
		}
		editTestReject(t, lib, e)
	}
	check("free", "free")
	check("g", "")
	lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "b", ruleID: "one", lineID: "free"})
	check("direct", "free")
}

func TestSceneBrowserNewSelection(t *testing.T) {
	lib := editTestApply(t, routeFixture(t), catalogEdit{op: "addBinding", id: "a", ruleID: "one", lineID: "free"})
	for _, automatic := range []bool{true, false} {
		src := lib
		if !automatic {
			src = strings.Replace(src, `"mobile_automatic":true`, `"mobile_automatic":false`, 1)
		}
		c, err := projectLibrary(src)
		if err != nil || c.automatic != automatic {
			t.Fatal("fixture")
		}
		for _, keep := range []bool{true, false} {
			for _, line := range []string{"free", "direct", "g"} {
				e := catalogEdit{op: "scene", name: "New", lineID: line, keepSelection: keep}
				body, ok := c.vpnPreview(e)
				if !ok || strings.Contains(body, ".invalid") || !strings.Contains(body, "Free") || strings.Contains(body, "保留当前场景") != keep || strings.Contains(body, "保持开启") != (keep && automatic) || strings.Contains(body, "自动选择将关闭") != (!keep && automatic) {
					t.Fatal(body)
				}
				vpn, ok := c.proposedVPN(e)
				if !ok || (vpn == "free") != (line == "free") || strings.Contains(body, "无可拨 VPN") != (line != "free") {
					t.Fatal("unexpected VPN")
				}
				out := editTestApply(t, src, e)
				editTestPreserved(t, out)
				after, err := projectLibrary(out)
				if err != nil || len(after.scenes) != len(c.scenes)+1 {
					t.Fatal("not created")
				}
				added := after.scenes[len(c.scenes)]
				active := added.id
				if keep {
					active = c.active
				}
				if added.vpnID != vpn || added.defaultID != line || added.bindings != 0 || after.active != active || after.automatic != (keep && automatic) || after.scene("a").vpnID != "free" {
					t.Fatal("creation changed selection or bindings")
				}
			}
		}
	}
	empty := `{"schemaVersion":3,"activeProfileID":"global-configuration","editingProfileID":"local","profiles":[{"id":"local","profile":{}}]}`
	c, err := projectLibrary(empty)
	if err != nil {
		t.Fatal(err)
	}
	e := catalogEdit{op: "scene", name: "First", lineID: "direct", keepSelection: true}
	if _, ok := c.vpnPreview(e); ok {
		t.Fatal("cannot retain missing scene")
	}
	editTestReject(t, empty, e)
	e.keepSelection = false
	if body, ok := c.vpnPreview(e); !ok || !strings.Contains(body, "暂无场景") {
		t.Fatal("first scene", body)
	}
}

func TestSceneBrowserDefaultReview(t *testing.T) {
	lib := routeFixture(t)
	for _, b := range []struct{ rule, line string }{{"one", "direct"}, {"two", "free"}} {
		lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", ruleID: b.rule, lineID: b.line})
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	e := catalogEdit{op: "scene", id: "a", name: "Renamed", previousLineID: "direct", lineID: "g"}
	body, ok := c.sceneEditPreview(e)
	if !ok {
		t.Fatal("missing edit review")
	}
	var group memberChoice
	for _, r := range c.lineChoices() {
		if r.id == "g" {
			group = r
		}
	}
	batch, review, ok := c.sceneDefaultDraft(group, []string{"a", "b"})
	pages := review.pages
	if !ok || len(pages) != 2 {
		t.Fatal(pages)
	}
	for _, page := range []string{body, pages[0]} {
		for _, want := range []string{"原默认出口　F3 第", "新默认出口　F3 第", "F6 第 2 条映射优先于默认出口", "单目标 VPN 保持不变", "当前配置　F3 第", "保存后　　F3 第"} {
			if !strings.Contains(page, want) {
				t.Fatal(want, page)
			}
		}
		if strings.Contains(page, ".invalid") || strings.Contains(page, "SENSITIVE") {
			t.Fatal(page)
		}
	}
	if strings.Contains(pages[1], "映射优先") || !strings.Contains(pages[1], "保存后无可拨 VPN") {
		t.Fatal(pages[1])
	}
	for _, change := range []catalogEdit{e, batch} {
		after, err := projectLibrary(editTestApply(t, lib, change))
		if err != nil || after.scene("a").defaultID != "g" || after.scene("a").vpnID != "free" || after.active != c.active {
			t.Fatal("preview does not match save")
		}
	}
	e.previousLineID = "off"
	if _, ok := c.sceneEditPreview(e); ok {
		t.Fatal("stale preview")
	}
	e = catalogEdit{op: "scene", id: "b", name: "Other", previousLineID: "direct", lineID: "free"}
	for i, l := range c.lines {
		if l.id == "free" {
			c.lines[i].insecure = true
		}
	}
	if text, ok := c.sceneEditPreview(e); !ok || !strings.Contains(text, "采用新默认出口") || !strings.Contains(text, "当前无法拨号") {
		t.Fatal(text)
	}
}

func TestMappingBrowserVPNOrigins(t *testing.T) {
	lib := routeFixture(t)
	lib = editTestApply(t, lib, catalogEdit{op: "defaultOutlet", id: "a", previousLineID: "direct", lineID: "free"})
	first, second := bindingTarget{0, "one", "direct"}, bindingTarget{1, "two", "free"}
	for _, b := range []bindingTarget{first, second} {
		lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", ruleID: b.rule, lineID: b.line})
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		edit    catalogEdit
		mapping int
		rule    string
		origin  string
	}{
		{catalogEdit{op: "removeBinding", id: "a", ruleID: "one", lineID: "direct"}, 1, "two", "F6 第 1 条映射 · F8 #2"},
		{catalogEdit{op: "removeBindings", id: "a", bindingTargets: []bindingTarget{second}}, 0, "", "默认出口"},
		{catalogEdit{op: "setBindings", id: "a", bindingTargets: []bindingTarget{first}, lineID: "free"}, 1, "one", "F6 第 1 条映射 · F8 #1"},
		{catalogEdit{op: "moveBinding", id: "a", bindingTargets: []bindingTarget{second, first}}, 1, "two", "F6 第 1 条映射 · F8 #2"},
		{catalogEdit{op: "reorderBindings", id: "a", bindingTargets: []bindingTarget{second, first}}, 1, "two", "F6 第 1 条映射 · F8 #2"},
	} {
		ch, ok := c.projectVPNChange(tc.edit)
		if !ok || ch.before != (vpnChoice{"free", "two", 2}) || ch.after != (vpnChoice{"free", tc.rule, tc.mapping}) {
			t.Fatal(tc.edit.op, ch)
		}
		body, ok := c.vpnPreview(tc.edit)
		if !ok || !strings.Contains(body, "当前来源　F6 第 2 条映射 · F8 #2") || !strings.Contains(body, "保存后来源　"+tc.origin) || !strings.Contains(body, "单目标 VPN 保持不变") || strings.Contains(body, ".invalid") || strings.Contains(body, "SENSITIVE") {
			t.Fatal(tc.edit.op, body)
		}
		after, err := projectLibrary(editTestApply(t, lib, tc.edit))
		if err != nil || after.scene("a").vpnID != ch.after.lineID || after.active != c.active {
			t.Fatal(tc.edit.op, err)
		}
		if tc.mapping > 0 {
			b := after.mappings["a"].bindings[tc.mapping-1]
			if b.rule != tc.rule || b.line != "free" {
				t.Fatal(tc.edit.op, b)
			}
		}
	}
}
