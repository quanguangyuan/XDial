package main

import (
	"strings"
	"testing"
)

func lineOutletsFixture(t *testing.T) (catalog, string, memberChoice, memberChoice) {
	t.Helper()
	lib := strings.Replace(interleavedFixture(t), `"name":"A"`, `"name":"A","bindings":[{"rule_set_id":"one","line_id":"direct"}]`, 1)
	lib = strings.Replace(lib, `"line_id":"other"`, `"line_id":"direct"`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	var source, target memberChoice
	for _, row := range c.lineChoices() {
		switch row.id {
		case "direct":
			source = row
		case "free":
			target = row
		}
	}
	return c, lib, source, target
}

func TestLineBrowserMigrateOutlets(t *testing.T) {
	c, lib, from, to := lineOutletsFixture(t)
	opts := c.ruleOutletOptions(c.lineUses[from.id], to)
	if len(opts.available) != 3 || opts.available[0].ordinal != 2 || opts.available[2].ordinal != 5 {
		t.Fatal(opts)
	}
	ids := []string{"2", "4", "5"}
	e, pages, ok := c.lineOutletDraft(from, to, ids)
	if !ok || len(pages) != 2 || !strings.Contains(pages[1], "2 个条件") || !strings.Contains(pages[1], "引用 #5") || !strings.Contains(pages[0], "规则 F8 #") || strings.Contains(strings.Join(pages, ""), "SENSITIVE") {
		t.Fatal(pages)
	}
	next := editTestApply(t, lib, e)
	editTestPreserved(t, next)
	after, err := projectLibrary(next)
	if err != nil || after.active != c.active || after.automatic != c.automatic || !after.mappings["b"].interleaved {
		t.Fatal("scenario changed")
	}
	for _, sc := range editTestProfile(t, next).Scenarios {
		if sc.DefaultLineID != "direct" {
			t.Fatal("changed fallback")
		}
		for _, b := range sc.Bindings {
			if b.LineID != "free" {
				t.Fatal("missed binding")
			}
		}
	}
	if !strings.Contains(next, `"match_order":["last","one","first"]`) || !strings.Contains(next, `"condition_ids":["first","last"]`) {
		t.Fatal("condition order lost")
	}
	editTestReject(t, next, e)
	remote := strings.Replace(strings.Replace(lib, `"profiles":[`, `"profiles":[`+editRemote+",", 1), `"b":"local"`, `"b":"remote"`, 1)
	editTestReject(t, remote, e)
	stale := strings.Replace(lib, `"line_id":"direct","condition_ids"`, `"line_id":"q","condition_ids"`, 1)
	editTestReject(t, stale, e)
	for _, bad := range [][]string{{"1"}, {"3"}, {"6"}, {"2", "2"}, {"2", "0"}} {
		if _, _, ok := c.lineOutletDraft(from, to, bad); ok {
			t.Fatal(bad)
		}
	}
	if _, _, ok := c.lineOutletDraft(from, from, ids); ok {
		t.Fatal("same outlet")
	}
	e.previousLineID = "q"
	editTestReject(t, lib, e)
	partial, _, ok := c.lineOutletDraft(from, to, []string{"5"})
	if !ok {
		t.Fatal("partial selection")
	}
	p := editTestProfile(t, editTestApply(t, lib, partial))
	if p.Scenarios[1].Bindings[0].LineID != "direct" || p.Scenarios[1].Bindings[1].LineID != "free" || p.Scenarios[0].Bindings[0].LineID != "direct" {
		t.Fatal("wrong selection")
	}
}
