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
	e, pages, ok := c.sceneDefaultDraft(target, ids)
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
