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

func TestLineBrowserMigrateVPNReferencesWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	c, _, from, to := vpnMigrationFixture(t)
	for _, mode := range []string{"save", "stale", "cancel"} {
		tray = old
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		step, saves, confirms := 0, 0, 0
		changeMappingOutlets(c, ruleRow{}, from, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				return 1
			case 2:
				if len(items) != 8 || !strings.Contains(items[7].title, "2. 【单目标来源】") {
					t.Fatal(items)
				}
				return 3
			case 3:
				if !items[7].checked || !strings.Contains(items[0].title, "1 条映射") {
					t.Fatal(items)
				}
				return 0
			}
			return 5
		}, func(string) string { return "场景=#1 单目标=来源" }, func(_ uintptr, _, _ string, fields []formField, _ string) bool {
			for i, n := range fields[2].ordinals {
				if n == to.ordinal {
					fields[2].Selected = i
					return true
				}
			}
			t.Fatal("target missing")
			return false
		}, func(_, body string, _ uintptr) bool {
			confirms++
			if !strings.Contains(body, "仅来源变化 1 个 · #1") || !strings.Contains(body, "保存后来源　F6 第 2 条映射") || strings.Contains(body, "引用 #3") {
				t.Fatal(body)
			}
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if len(e.sceneBindings) != 1 || len(e.sceneBindings["a"]) != 1 || e.sceneBindings["a"][0].index != 0 {
				t.Fatal(e)
			}
		})
		if confirms != 1 || saves > 1 || (saves == 1) != (mode == "save") || tray.phase != trayIdle || tray.catalog.active != c.active {
			t.Fatal(mode, confirms, saves)
		}
	}
}
