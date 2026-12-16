package main

import (
	"strings"
	"testing"
)

func TestTrayRuleBrowser(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := ruleBrowserFixture()
	tray.catalog = c
	step := 0
	rule, ok := chooseRule(c, "a", "test", func(items []menuItem) int {
		step++
		switch step {
		case 1:
			if !items[3].checked || len(items) != 7 {
				t.Fatal(items)
			}
			return 3
		case 2:
			if !items[5].disabled || !items[7].disabled || !strings.Contains(items[5].title, "已绑定") {
				t.Fatal(items)
			}
			return 1
		case 3:
			if len(items) != 7 || !items[6].disabled {
				t.Fatal(items)
			}
			return 3
		case 4:
			if len(items) != 6 || !strings.HasPrefix(items[5].title, "2.") {
				t.Fatal(items)
			}
			return 5
		}
		t.Fatal("unexpected action")
		return -1
	}, func(string) string { return "shared west" })
	if !ok || rule.id != "west" || step != 4 {
		t.Fatal(rule, ok)
	}
	if _, ok := chooseRule(c, "a", "", func([]menuItem) int { tray.catalog.revision[0] ^= 1; return 5 }, nil); ok {
		t.Fatal("stale accepted")
	}
	tray.catalog = c
	tray.phase = trayOnline
	if _, ok := chooseRule(c, "a", "", func([]menuItem) int { t.Fatal("online edit"); return -1 }, nil); ok {
		t.Fatal("online binding")
	}
	r, ok := chooseRule(c, "", "", func(items []menuItem) int {
		if !items[4].disabled {
			t.Fatal("online create")
		}
		return 6
	}, nil)
	if !ok || r.id != "east" {
		t.Fatal("read-only access lost")
	}
}

func TestTrayRuleCopy(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := ruleBrowserFixture()
	c.sources = []sourceRow{{ID: "remote", Remote: true}, {ID: "dest", Name: "Same"}, {ID: "owner", Name: "Same"}}
	c.editorID = "dest"
	c.ruleSources = map[string]string{"unused": "owner"}
	r := c.rules[3]
	r.name = "Local"
	r.refs = 1
	c.rules[0].name = "LOCAL 副本"
	tray.catalog = c
	tray.phase = trayIdle
	attempts, reports := 0, 0
	showRuleCopy(c, r, func(_ uintptr, title, hint string, fields []formField, action string) bool {
		if action != "复制" || len(fields) != 2 || len(fields[1].Choices) != 2 || fields[1].Choices[1] != "第 3 项 · Same" || attempts == 0 && (fields[0].Value != "Local 副本 2" || fields[1].Selected != 1) || attempts == 1 && fields[1].Selected != 0 {
			t.Fatal("unexpected copy form")
		}
		fields[1].Selected = 0
		fields[0].Value = "Copy"
		return true
	}, func(e catalogEdit) error {
		attempts++
		if e.targetSourceID != "dest" || e.index != 1 || e.id != r.id || e.op != "copyRule" || e.name != "Copy" || attempts > 2 {
			t.Fatal("unexpected edit")
		}
		if attempts == 1 {
			return errRuleCopyName
		}
		return nil
	}, func(error) { reports++ })
	if attempts != 2 || reports != 1 {
		t.Fatal("duplicate name")
	}
	showRuleCopy(c, c.rules[0], nil, nil, nil)
	tray.phase = trayOnline
	showRuleCopy(c, r, nil, nil, nil)
	tray.phase = trayIdle
	showRuleCopy(c, r, func(uintptr, string, string, []formField, string) bool { return false }, nil, nil)
	showRuleCopy(c, r, func(uintptr, string, string, []formField, string) bool { tray.catalog.revision[0]++; return true }, nil, func(e error) {
		if e != errChanged {
			t.Fatal(e)
		}
		reports++
	})
	if reports != 2 {
		t.Fatal("stale copy")
	}
}

func TestTrayRuleReferenceSearch(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := ruleUseFixture()
	tray.catalog = c
	tray.phase = trayOnline
	uses := c.ruleUses("east")
	step := 0
	got := chooseReference(c, "Rule", uses, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			if len(items) != 7 || !items[4].checked || !items[5].checked || items[6].checked || !items[3].disabled {
				t.Fatal(items)
			}
			return 2
		case 2:
			if len(items) != 5 || !items[4].disabled {
				t.Fatal(items)
			}
			return 3
		case 3:
			if len(items) != 7 {
				t.Fatal(items)
			}
			return 2
		case 4:
			if len(items) != 5 || !strings.Contains(items[4].title, "映射 3") || !items[4].checked || items[4].disabled {
				t.Fatal(items)
			}
			return 4
		}
		t.Fatal("extra picker")
		return -1
	}, func(string) string {
		if step == 1 {
			return "absent"
		}
		return "alpha east"
	})
	if got.kind != "mapping" || got.index != 2 || got.owner != "a" || tray.catalog.active != "a" {
		t.Fatal(got)
	}
	for _, invalidate := range []func(){func() { tray.phase = trayIdle }, func() { tray.catalog.revision[0]++ }, func() { tray.quitting = true }} {
		tray.catalog = c
		tray.phase = trayOnline
		tray.quitting = false
		if chooseReference(c, "Rule", uses, func([]menuItem) int { invalidate(); return 5 }, nil).kind != "" {
			t.Fatal("stale jump")
		}
	}
}

func TestRuleBrowserAddToSceneWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"save", "cancel", "stale", "directory", "duplicate", "remote", "interleaved"} {
		m := mappingRow{}
		switch mode {
		case "duplicate":
			m.bindings = []bindingRow{{rule: "one"}}
		case "remote":
			m.remote = true
		case "interleaved":
			m.interleaved = true
		}
		c.mappings["a"] = m
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		tray.options.dir = "fixture"
		blocked := mode == "duplicate" || mode == "remote" || mode == "interleaved"
		forms, saves := 0, 0
		addRuleMapping(c, c.rules[0], func(items []menuItem) int {
			if items[4].disabled != blocked {
				t.Fatal(mode, items)
			}
			if blocked {
				return 4
			}
			return 5
		}, nil, func(_ uintptr, _, _ string, fields []formField, _ string) bool {
			forms++
			if forms > 1 || !strings.Contains(fields[0].Value, "F8 第 1 项") {
				t.Fatal(mode)
			}
			fields[2].Selected = 0
			return mode != "cancel"
		}, func(_, body string, _ uintptr) bool {
			if !strings.Contains(body, "映射 2") {
				t.Fatal(body)
			}
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			if mode == "directory" {
				tray.options.dir = "changed"
			}
			return true
		}, func(e catalogEdit) {
			saves++
			if e.id != "b" || len(e.ruleIDs) != 1 || e.ruleIDs[0] != "one" {
				t.Fatal(e)
			}
		})
		if (forms == 0) != blocked || (saves == 1) != (mode == "save") {
			t.Fatal(mode, forms, saves)
		}
	}
}

func TestTrayLineReferencePages(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, uses := referenceListFixture()
	c.lineUses = map[string][]lineUse{"line": uses}
	tray.catalog, tray.phase, tray.quitting, tray.options.dir = c, trayOnline, false, "first"
	step := 0
	got := chooseLineReferences(c, lineRow{id: "line"}, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 2
		case 2:
			return 4
		case 3:
			return 6
		case 4:
			return 9
		}
		t.Fatal("extra menu")
		return -1
	}, func(string) string { return "同名" })
	if got != uses[32] || tray.catalog.active != "a" {
		t.Fatal(got)
	}
	got = chooseReference(c, "引用", uses, func([]menuItem) int { tray.options.dir = "second"; return 10 }, nil)
	if got != (lineUse{}) {
		t.Fatal("changed directory allowed navigation")
	}
}
