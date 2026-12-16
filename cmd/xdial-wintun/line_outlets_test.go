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
	e, review, ok := c.lineOutletDraft(from, to, ids)
	pages := review.pages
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

func vpnMigrationFixture(t *testing.T) (catalog, string, memberChoice, memberChoice) {
	t.Helper()
	c, lib := mappingSourceFixture(t)
	var from, to memberChoice
	for _, l := range c.lineChoices() {
		switch l.id {
		case "free":
			from = l
		case "direct":
			to = l
		}
	}
	return c, lib, from, to
}

func TestLineBrowserMigrateVPNReferences(t *testing.T) {
	c, lib, from, to := vpnMigrationFixture(t)
	uses := c.lineUses[from.id]
	opts := c.ruleOutletOptions(uses, to)
	for query, want := range map[string]int{"单目标=来源": 2, "#2,3 场景=#1 映射=#2 单目标=重复": 3, "#3 单目标=来源": 0, "场景=#2": 0, "映射=#1 单目标=重复": 0, "单目标=普通": 0, "单目标=来源 单目标=重复": 0, "单目标=未知": 0} {
		rows := opts.rowFilter(opts.available, query, nil, false)
		if want == 0 && len(rows) == 0 {
			continue
		}
		if len(rows) != 1 || rows[0].ordinal != want {
			t.Fatal(query, rows)
		}
	}
	if rows := opts.rowFilter(opts.available, "单目标=来源", map[string]bool{"3": true}, true); len(rows) != 0 {
		t.Fatal(rows)
	}
	// F8 only sees the later rule. Its role still depends on the first mapping.
	ruleOpts := c.ruleOutletOptions(c.ruleUses("two"), to)
	if rows := ruleOpts.rowFilter(ruleOpts.available, "映射=#2 单目标=重复", nil, false); len(rows) != 1 || !strings.Contains(rows[0].label, "F6 第 1 条优先") {
		t.Fatal(rows)
	}
	for _, tc := range []struct {
		query   string
		mapping int
		lines   [2]string
	}{
		{"单目标=来源", 2, [2]string{"direct", "free"}},
		{"单目标=重复", 1, [2]string{"free", "direct"}},
		{"场景=#1", 0, [2]string{"direct", "direct"}},
	} {
		rows := opts.rowFilter(opts.available, tc.query, nil, false)
		var ids []string
		for _, row := range rows {
			ids = append(ids, row.id)
		}
		e, review, ok := c.lineOutletDraft(from, to, ids)
		pages := review.pages
		if !ok || len(pages) != 1 || !strings.Contains(pages[0], "当前来源　F6 第 1 条映射") {
			t.Fatal(tc, pages)
		}
		next, err := projectLibrary(editTestApply(t, lib, e))
		if err != nil {
			t.Fatal(err)
		}
		v := next.savedVPN(next.scene("a"))
		bindings := next.mappings["a"].bindings
		if v.mapping != tc.mapping || v.lineID != "free" || !strings.Contains(pages[0], "保存后来源　"+next.vpnOrigin(v)) || bindings[0].line != tc.lines[0] || bindings[1].line != tc.lines[1] || next.scene("a").defaultID != "free" || next.active != c.active || next.automatic != c.automatic {
			t.Fatal(tc, pages, v, bindings)
		}
	}
	m := c.mappings["a"]
	m.remote = true
	c.mappings["a"] = m
	locked := c.ruleOutletOptions(uses, to)
	if rows := locked.rowFilter(locked.blocked, "单目标=来源", nil, false); len(locked.available) != 0 || len(rows) != 1 || !strings.Contains(rows[0].label, "订阅只读") {
		t.Fatal(rows)
	}
	if _, _, ok := c.lineOutletDraft(from, to, []string{"2"}); ok {
		t.Fatal("read-only mapping selected")
	}
	ordinary, _, source, target := lineOutletsFixture(t)
	other := ordinary.ruleOutletOptions(ordinary.lineUses[source.id], target)
	if rows := other.rowFilter(other.available, "单目标=普通 场景=#2 映射=#2", nil, false); len(rows) != 1 || rows[0].ordinal != 5 {
		t.Fatal(rows)
	}
}
