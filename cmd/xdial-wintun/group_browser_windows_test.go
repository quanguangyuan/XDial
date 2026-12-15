package main

import (
	"strings"
	"testing"
)

func TestTrayGroupBrowser(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := groupBrowserFixture(t)
	tray.catalog = c
	tray.phase = trayIdle
	tray.options.dir = "synthetic"
	step := 0
	choice := chooseGroup(c, "test", func(items []menuItem) int {
		step++
		switch step {
		case 1, 3:
			if !items[2].disabled || len(items) != 10 || items[6].title != "" {
				t.Fatal(items)
			}
			return 1
		case 2:
			if len(items) != 8 || !items[7].disabled || items[2].disabled {
				t.Fatal(items)
			}
			return 2
		case 4:
			if len(items) != 8 || !strings.HasPrefix(items[7].title, "3.") || !strings.Contains(items[7].title, "订阅成员只读") {
				t.Fatal(items)
			}
			return 7
		}
		t.Fatal("extra menu")
		return -1
	}, func(string) string {
		if step == 1 {
			return "missing"
		}
		return "group north"
	})
	if choice.op != "open" || choice.group.id != "g" || choice.group.selected != "p" {
		t.Fatal(choice)
	}
	pickAt := func(i int) string { return chooseGroup(c, "hint", func([]menuItem) int { return i }, nil).op }
	if pickAt(3) != "new" || pickAt(4) != "automaticGroups" || pickAt(5) != "groupIntervals" || pickAt(6) != "" {
		t.Fatal("real actions")
	}
	tray.phase = trayOnline
	if pickAt(3) != "" || pickAt(4) != "" || pickAt(5) != "" || pickAt(7) != "open" {
		t.Fatal("read-only browsing")
	}
	tray.phase = trayIdle
	tray.options.dir = ""
	if pickAt(6) != "demo" {
		t.Fatal("preview action")
	}
	if chooseGroup(c, "hint", func([]menuItem) int { tray.catalog.revision[0]++; return 6 }, nil).op != "" {
		t.Fatal("stale menu")
	}
}
