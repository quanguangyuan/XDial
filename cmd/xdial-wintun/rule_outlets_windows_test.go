package main

import (
	"strings"
	"testing"
)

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

func TestRuleBrowserPageReviewWindows(t *testing.T) {
	for _, tc := range []struct {
		steps       []int
		stale, save bool
	}{
		{[]int{2, 1, 2, 2, 4}, false, true}, {[]int{4}, false, false}, {[]int{2, 3}, false, false}, {[]int{2}, true, false}, {[]int{2, 2, 4}, true, false},
	} {
		current := true
		step, confirmed := 0, 0
		ok := reviewOutletPages(outletReview{pages: []string{"a", "b", "c"}, unchanged: []int{1, 2, 3}}, 9, 3, memberChoice{ordinal: 1}, func() bool { return current }, func(items []menuItem) int {
			if step >= len(tc.steps) {
				t.Fatal("extra step")
			}
			i := tc.steps[step]
			step++
			if tc.stale && step == len(tc.steps) {
				current = false
			}
			return i
		}, func(_, body string, _ uintptr) bool {
			if !strings.Contains(body, "选择不变 3 个 · #1 #2 #3") {
				t.Fatal(body)
			}
			confirmed++
			return true
		})
		if ok != tc.save || (confirmed == 1) != tc.save || step != len(tc.steps) {
			t.Fatal(tc, step, confirmed)
		}
	}
}

func TestRuleBrowserPageReselectWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, _ := ruleOutletFixture(t)
	tray.catalog = c
	tray.phase = trayIdle
	tray.quitting = false
	steps := []int{3, 0, 2, 3, 7, 0}
	step, saves := 0, 0
	changeRuleOutlets(c, c.rules[2], func(items []menuItem) int {
		if step >= len(steps) {
			t.Fatal("extra step")
		}
		if step == 4 && (!items[7].checked || !items[8].checked) {
			t.Fatal("lost selection")
		}
		i := steps[step]
		step++
		return i
	}, nil, func(_ uintptr, _, _ string, f []formField, _ string) bool { f[2].Selected = 0; return true }, func(string, string, uintptr) bool { return true }, func(e catalogEdit) {
		saves++
		if len(e.sceneBindings) != 1 || len(e.sceneBindings["b"]) != 1 {
			t.Fatal(e)
		}
	})
	if saves != 1 || step != len(steps) {
		t.Fatal(saves, step)
	}
}
