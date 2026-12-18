package main

import (
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/windowsdesktop"
)

func TestGroupBrowserIntervals(t *testing.T) {
	_, lib, _, _ := groupSlotsFixture(t)
	lib = strings.Replace(lib, `"id":"auto"`, `"id":"auto","group_interval":"2m"`, 1)
	lib = strings.Replace(lib, `"id":"fixed"`, `"id":"fixed","group_interval":"5m"`, 1)
	lib = strings.Replace(lib, `"profiles":[`, `"groupSources":{"spare":{"profileID":"local","followsMembers":true,"sourceMembers":["q","p"]}},"profiles":[`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	opts := c.intervalOptions("5m")
	if len(opts.blocked) != 1 || opts.available[0].ordinal != 2 {
		t.Fatal(opts)
	}
	ids := []string{"g", "auto", "spare"}
	e, pages, ok := c.intervalDraft(" 5m ", ids)
	if !ok || len(pages) != 3 || !strings.Contains(pages[0], "原间隔 · 2m") || !strings.Contains(pages[2], "自定义地址") || strings.Contains(strings.Join(pages, ""), "SENSITIVE") {
		t.Fatal(pages)
	}
	for _, bad := range []string{"0s", "31m", "invalid"} {
		if _, _, ok := c.intervalDraft(bad, ids); ok {
			t.Fatal(bad)
		}
	}
	for _, bad := range [][]string{nil, {"fixed"}, {"g", "missing"}, {"auto", "auto"}} {
		if _, _, ok := c.intervalDraft("5m", bad); ok {
			t.Fatal(bad)
		}
	}
	dir := t.TempDir()
	keys := &windowsdesktop.MemoryKeys{}
	store, err := windowsdesktop.LoadOrCreate(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Save(lib); err != nil {
		t.Fatal(err)
	}
	bad := e
	bad.timing.action = resetTestURL
	editTestReject(t, lib, bad)
	e.groupIntervals["g"] = intervalState{value: "2m"}
	if _, err = c.commit(store, e, trayView{}); err == nil {
		t.Fatal("stale interval accepted")
	}
	if data, err := store.Text(); err != nil || data != lib {
		t.Fatal("partial save")
	}
	e.groupIntervals["g"] = intervalState{}
	if _, err = c.commit(store, e, trayView{}); err != nil {
		t.Fatal(err)
	}
	fresh, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	text, err := fresh.Text()
	if err != nil {
		t.Fatal(err)
	}
	editTestPreserved(t, text)
	after, err := projectLibrary(text)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, `"group_url":"https://test.invalid/SENSITIVE"`) || !after.groups[2].followed {
		t.Fatal("lost settings")
	}
	for i, g := range after.groups {
		if g.automatic != c.groups[i].automatic || g.selected != c.groups[i].selected || strings.Join(g.members, ",") != strings.Join(c.groups[i].members, ",") || g.interval != []string{"5m", "5m", "5m", "", "5m"}[i] {
			t.Fatal(g)
		}
	}
	reset, pages, ok := after.intervalDraft("", ids)
	if !ok || !strings.Contains(pages[0], "默认 3m") {
		t.Fatal(pages)
	}
	out := editTestApply(t, text, reset)
	if strings.Count(out, `"group_interval"`) != 1 || !strings.Contains(out, `"group_url":"https://test.invalid/SENSITIVE"`) {
		t.Fatal("reset affected unrelated settings")
	}
}
