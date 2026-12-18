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

func TestGroupBrowserFilteredBatchWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := groupBrowserFixture(t)
	tray.catalog = c
	tray.phase = trayIdle
	tray.quitting = false
	tray.options.dir = "synthetic"
	for _, op := range []int{4, 5} {
		n := 0
		choice := chooseGroup(c, "test", func(items []menuItem) int {
			n++
			if n == 1 {
				return 1
			}
			if !strings.Contains(items[op].title, "筛选结果 1 组") {
				t.Fatal(items)
			}
			return op
		}, func(string) string { return "地址=自定义" })
		if len(choice.rows) != 1 || choice.rows[0].ordinal != 3 {
			t.Fatal(choice)
		}
		step, saves := 0, 0
		menu := func(items []menuItem) int {
			step++
			switch step {
			case 1, 2:
				return 1
			case 3:
				if len(items) != 8 || !strings.HasPrefix(items[7].title, "3. ") {
					t.Fatal(items)
				}
				return 3
			case 4:
				return 0
			}
			return 5
		}
		search := func(string) string {
			if step == 1 {
				return "missing"
			}
			return ""
		}
		notify := func(string, string, uintptr) bool { return true }
		save := func(e catalogEdit) {
			saves++
			if len(e.groupIntervals)+len(e.groupSlots) != 1 {
				t.Fatal(e)
			}
		}
		if op == 4 {
			restoreAutomaticGroups(c, choice.rows, menu, search, notify, save)
		} else {
			editGroupIntervals(c, choice.rows, menu, search, func(_ uintptr, _, _ string, f []formField, _ string) bool { f[0].Value = "5m"; return true }, notify, save)
		}
		if saves != 1 || step != 4 {
			t.Fatal(op, step, saves)
		}
	}
}
