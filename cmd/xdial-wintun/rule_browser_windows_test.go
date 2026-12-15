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
