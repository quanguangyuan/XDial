package main

import (
	"strings"
	"testing"
)

func TestGroupBrowserFilteredScope(t *testing.T) {
	c := groupBrowserFixture(t)
	c.groups[1].interval = "15m"
	c.groups[2].interval = "5m"
	rows := c.groupBrowserRows()
	for _, r := range rows {
		if strings.Contains(r.label, "SENSITIVE") || strings.Contains(r.label, ".invalid") {
			t.Fatal("private address in menu")
		}
	}
	for query, want := range map[string]string{"模式=固定 地址=自定义 间隔=5m": "g", "间隔=5m": "g", "#1,2 模式=自动": "auto", "模式=空组 间隔=默认": "draft", "地址=默认 模式=固定": "", "模式=未知": "", "间隔=3m": "draft", "自定义地址 north": "g", "#2 间隔=5m": ""} {
		got := c.filterGroups(rows, query)
		if want == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].id != want {
			t.Fatal(query, got)
		}
	}
	c.groups[1].interval = ""
	c.groups[1].invalidInterval = true
	if got := c.filterGroups(c.groupBrowserRows(), "间隔=无效"); len(got) != 1 || got[0].id != "auto" {
		t.Fatal(got)
	}
	scope := c.filterGroups(c.groupBrowserRows(), "#1,3")
	opts := scopeGroupOptions(c.automaticGroupOptions(), scope)
	if len(opts.available) != 1 || opts.available[0].ordinal != 3 || len(opts.blocked) != 1 || opts.blocked[0].ordinal != 1 {
		t.Fatal(opts)
	}
	if empty := scopeGroupOptions(c.intervalOptions("1m"), nil); len(empty.available)+len(empty.blocked) != 0 {
		t.Fatal("empty scope widened")
	}
	_, lib, _, _ := groupSlotsFixture(t)
	groups, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	chosen := groups.filterGroups(groups.groupBrowserRows(), "地址=自定义")
	filtered := scopeGroupOptions(groups.intervalOptions("5m"), chosen)
	if len(filtered.available) != 1 || filtered.available[0].id != "g" {
		t.Fatal(filtered)
	}
	edit, _, ok := groups.intervalDraft("5m", []string{filtered.available[0].id})
	if !ok {
		t.Fatal("no draft")
	}
	after, err := projectLibrary(editTestApply(t, lib, edit))
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range after.groups {
		if (g.interval == "5m") != (g.id == "g") {
			t.Fatal("changed unselected group")
		}
	}
}
