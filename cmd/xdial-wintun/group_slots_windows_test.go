package main

import (
	"strings"
	"testing"
)

func TestLineBrowserGroupSlotsWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, _, old, target := groupSlotsFixture(t)
	for _, mode := range []string{"save", "cancel", "stale"} {
		tray = saved
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		step, confirms, saves := 0, 0, 0
		changeGroupSlots(c, old, func(items []menuItem) int {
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
			for i, n := range f[2].ordinals {
				if n == old.ordinal {
					t.Fatal("old selectable")
				}
				if n == target.ordinal {
					f[2].Selected = i
				}
			}
			return true
		}, func(_, body string, _ uintptr) bool {
			confirms++
			if !strings.Contains(body, "F5 第 5 组") {
				t.Fatal(body)
			}
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if len(e.groupSlots) != 1 || e.groupSlots["g"].selected != "p" {
				t.Fatal(e)
			}
		})
		if confirms != 1 || (saves == 1) != (mode == "save") {
			t.Fatal(mode, confirms, saves)
		}
	}
}
