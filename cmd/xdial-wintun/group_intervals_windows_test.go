package main

import (
	"strings"
	"testing"
)

func TestGroupBrowserIntervalsWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, _, _, _ := groupSlotsFixture(t)
	for _, mode := range []string{"save", "cancel", "stale"} {
		tray = saved
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		step, saves, confirms, forms := 0, 0, 0, 0
		editGroupIntervals(c, c.groupBrowserRows(), func(items []menuItem) int {
			step++
			switch step {
			case 1:
				return 1
			case 2:
				if len(items) != 8 || !strings.HasPrefix(items[7].title, "5. ") {
					t.Fatal(items)
				}
				return 3
			case 3:
				return 0
			}
			return 5
		}, func(string) string { return "#5" }, func(_ uintptr, _, _ string, f []formField, _ string) bool {
			forms++
			if len(f) != 1 || forms > 2 {
				t.Fatal(forms)
			}
			f[0].Value = "31m"
			if forms == 2 {
				f[0].Value = "5m"
			}
			return true
		}, func(_, body string, _ uintptr) bool {
			if forms == 1 {
				return true
			}
			confirms++
			if !strings.Contains(body, "F5 第 5 组") || strings.Contains(body, "SENSITIVE") {
				t.Fatal(body)
			}
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if e.op != "groupIntervals" || len(e.groupIntervals) != 1 || e.timing.interval != "5m" {
				t.Fatal(e)
			}
		})
		if confirms != 1 || (saves == 1) != (mode == "save") {
			t.Fatal(mode, confirms, saves)
		}
	}
}
