package main

import (
	"strings"
	"testing"
)

func TestLineBrowserMigrateOutletsWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, _, from, to := lineOutletsFixture(t)
	for _, mode := range []string{"save", "stale", "cancel"} {
		tray = saved
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		step, saves, confirm := 0, 0, 0
		changeMappingOutlets(c, ruleRow{}, from, func(items []menuItem) int {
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
		}, func(string) string { return "#5" }, func(_ uintptr, _, _ string, fields []formField, _ string) bool {
			if !fields[0].ReadOnly || fields[0].Label != "原出口" {
				t.Fatal("source")
			}
			for i, n := range fields[2].ordinals {
				if n == from.ordinal {
					t.Fatal("old outlet selectable")
				}
				if n == to.ordinal {
					fields[2].Selected = i
				}
			}
			return true
		}, func(_, body string, _ uintptr) bool {
			confirm++
			if !strings.Contains(body, "引用 #5") {
				t.Fatal(body)
			}
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if e.op != "lineOutlets" || len(e.sceneBindings) != 1 || e.sceneBindings["b"][0].index != 1 {
				t.Fatal(e)
			}
		})
		if confirm != 1 || (saves == 1) != (mode == "save") {
			t.Fatal(mode, confirm, saves)
		}
	}
}
