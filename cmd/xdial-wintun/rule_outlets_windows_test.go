package main

import "testing"

func TestRuleBrowserOutletsWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, _ := ruleOutletFixture(t)
	for _, mode := range []string{"save", "stale", "cancel"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		step, saves := 0, 0
		changeRuleOutlets(c, c.rules[2], func(items []menuItem) int {
			step++
			switch step {
			case 1:
				return 1
			case 2:
				if len(items) != 8 {
					t.Fatal(items)
				}
				return 3
			case 3:
				return 0
			}
			return 5
		}, func(string) string { return "#2" }, func(_ uintptr, _, _ string, fields []formField, _ string) bool { fields[2].Selected = 0; return true }, func(_, body string, _ uintptr) bool {
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if len(e.sceneBindings) != 1 || len(e.sceneBindings["b"]) != 1 {
				t.Fatal(e)
			}
		})
		if step < 3 || (saves == 1) != (mode == "save") {
			t.Fatal(mode, step, saves)
		}
	}
}
