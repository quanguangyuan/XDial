package main

import (
	"strings"
	"testing"
)

func sceneDefaultsFixture(t *testing.T) (catalog, string, memberChoice) {
	t.Helper()
	lib := strings.Replace(routeFixture(t), `"name":"B"`, `"name":"A"`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range c.lineChoices() {
		if line.id == "free" {
			return c, lib, line
		}
	}
	t.Fatal("missing fixture line")
	return catalog{}, "", memberChoice{}
}

func TestLineBrowserSceneDefaults(t *testing.T) {
	c, lib, target := sceneDefaultsFixture(t)
	ids := []string{"a", "b"}
	e, review, ok := c.sceneDefaultDraft(target, ids)
	pages := review.pages
	if !ok || len(pages) != 2 || !strings.Contains(pages[0], "F2 第 1 项") || !strings.Contains(pages[1], "F2 第 2 项") || !strings.Contains(pages[1], "保留 1 条") {
		t.Fatal(pages)
	}
	for _, page := range pages {
		if !strings.Contains(page, "保存后") || strings.Contains(page, "确认保存") || strings.Contains(page, ".invalid") {
			t.Fatal(page)
		}
	}
	next := editTestApply(t, lib, e)
	editTestPreserved(t, next)
	after, err := projectLibrary(next)
	if err != nil || after.active != c.active || after.automatic != c.automatic || len(after.sceneDefaultOptions(target).blocked) != 2 || after.mappings["b"].bindings[0].line != "other" {
		t.Fatal("unexpected side effects")
	}
	for _, id := range ids {
		if after.scene(id).defaultID != "free" || after.scene(id).vpnID != "free" {
			t.Fatal(id)
		}
	}
	editTestReject(t, next, e)
	stale := editTestApply(t, lib, catalogEdit{op: "defaultOutlet", id: "b", previousLineID: "direct", lineID: "q"})
	editTestReject(t, stale, e)
	remote := strings.Replace(strings.Replace(lib, `"profiles":[`, `"profiles":[`+editRemote+",", 1), `"b":"local"`, `"b":"remote"`, 1)
	editTestReject(t, remote, e)
	for _, line := range []string{"off", "missing", "direct"} {
		bad := e
		bad.lineID = line
		editTestReject(t, lib, bad)
	}
	for _, bad := range [][]string{nil, {"a", "a"}, {"a", "missing"}} {
		if _, _, ok := c.sceneDefaultDraft(target, bad); ok {
			t.Fatal(bad)
		}
	}
	wrong := target
	wrong.ordinal++
	if _, _, ok := c.sceneDefaultDraft(wrong, ids); ok {
		t.Fatal("stale ordinal")
	}
	c.scenes[1].subscriptionDefault = true
	opts := c.sceneDefaultOptions(target)
	if len(opts.available) != 1 || len(opts.blocked) != 1 || opts.blocked[0].ordinal != 2 || !strings.Contains(opts.blocked[0].label, "只读") {
		t.Fatal(opts)
	}
	if _, _, ok := c.sceneDefaultDraft(target, ids); ok {
		t.Fatal("subscription edited")
	}
	e.sceneDefaults["missing"] = "direct"
	editTestReject(t, lib, e)
}

func TestLineBrowserSceneDefaultFilters(t *testing.T) {
	c, lib, target := sceneDefaultsFixture(t)
	opts := c.sceneDefaultOptions(target)
	chosen := map[string]bool{"b": true}
	for _, q := range []string{"#2 来源=本地 默认=直连 映射=有", "VPN=无 映射=有", ""} {
		rows := opts.sceneFilter(opts.available, q, chosen, true)
		if len(rows) != 1 || rows[0].id != "b" || rows[0].ordinal != 2 {
			t.Fatal(q, rows)
		}
	}
	for _, q := range []string{"映射=无", "#2,0 默认=直连", "VPN=可拨", "默认=未知"} {
		if rows := opts.sceneFilter(opts.available, q, chosen, true); len(rows) != 0 {
			t.Fatal(q, rows)
		}
	}
	ids := chosenMembers(opts.available, chosen)
	e, _, ok := c.sceneDefaultDraft(target, ids)
	if !ok {
		t.Fatal(ids)
	}
	after, err := projectLibrary(editTestApply(t, lib, e))
	if err != nil || after.scene("a").defaultID != "direct" || after.scene("b").defaultID != "free" || after.active != c.active {
		t.Fatal("wrong scene updated")
	}
	opts = after.sceneDefaultOptions(target)
	if rows := opts.sceneFilter(opts.blocked, "默认=vpn VPN=可拨", nil, false); len(rows) != 1 || rows[0].ordinal != 2 || !strings.Contains(rows[0].label, "出口相同") {
		t.Fatal(rows)
	}
	remote := strings.Replace(strings.Replace(lib, `"profiles":[`, `"profiles":[`+editRemote+",", 1), `"b":"local"`, `"b":"remote"`, 1)
	c, err = projectLibrary(remote)
	if err != nil {
		t.Fatal(err)
	}
	opts = c.sceneDefaultOptions(target)
	query := "#2 来源=订阅 映射=有"
	if rows := opts.sceneFilter(opts.available, query, nil, false); len(rows) != 0 {
		t.Fatal(rows)
	}
	if rows := opts.sceneFilter(opts.blocked, query, nil, false); len(rows) != 1 || rows[0].id != "b" || !strings.Contains(rows[0].label, "只读") {
		t.Fatal(rows)
	}
}

func TestLineBrowserSceneDefaultImpact(t *testing.T) {
	_, lib, _, direct := vpnMigrationFixture(t)
	lib = editTestApply(t, lib, catalogEdit{op: "defaultOutlet", id: "b", previousLineID: "direct", lineID: "free"})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	e, r, ok := c.sceneDefaultDraft(direct, []string{"b", "a"})
	if !ok || len(r.pages) != 2 || !strings.Contains(r.pages[0], "本场景 · 失去 VPN") || !strings.Contains(r.pages[1], "本场景 · 选择不变") {
		t.Fatal(r)
	}
	for _, want := range []string{"失去 VPN 1 个 · #2", "选择不变 1 个 · #1", "其中 F6 映射优先 1 个 · #1"} {
		if !strings.Contains(r.summary(), want) {
			t.Fatal(r.summary())
		}
	}
	after, err := projectLibrary(editTestApply(t, lib, e))
	if err != nil {
		t.Fatal(err)
	}
	if after.scene("b").vpnID != "" || after.scene("a").vpnID != "free" || after.scene("a").defaultID != "direct" || after.scene("b").defaultID != "direct" || after.active != c.active || after.automatic != c.automatic {
		t.Fatal("saved defaults differ from preview")
	}
	_, only, ok := c.sceneDefaultDraft(direct, []string{"b"})
	if !ok || len(only.overridden) != 0 || len(only.unchanged) != 0 || !strings.Contains(only.summary(), "失去 VPN 1 个 · #2") {
		t.Fatal(only)
	}
	for i, l := range c.lines {
		if l.id == "free" {
			c.lines[i].insecure = true
		}
	}
	_, blocked, ok := c.sceneDefaultDraft(direct, []string{"a"})
	if !ok || !strings.Contains(blocked.summary(), "其中保存后不可拨 1 个 · #1") {
		t.Fatal(blocked)
	}
}
