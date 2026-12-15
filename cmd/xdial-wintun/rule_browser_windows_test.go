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
	r := c.rules[3]
	r.name = "Local"
	r.refs = 1
	c.rules[0].name = "LOCAL 副本"
	tray.catalog = c
	tray.phase = trayIdle
	attempts, reports := 0, 0
	showRuleCopy(c, r, func(_ uintptr, title, hint string, fields []formField, action string) bool {
		if action != "复制" || len(fields) != 1 || fields[0].Value != "Local 副本 2" && attempts == 0 {
			t.Fatal("unexpected copy form")
		}
		fields[0].Value = "Copy"
		return true
	}, func(e catalogEdit) error {
		attempts++
		if e.id != r.id || e.op != "copyRule" || e.name != "Copy" || attempts > 2 {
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
