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

func TestLineBrowserRemoveAcrossGroupsWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, _, old, _ := groupSlotsFixture(t)
	for _, mode := range []string{"save", "cancel", "stale"} {
		tray = saved
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		steps := []int{3, 0, 2, 3, 7, 0}
		step, saves, confirms := 0, 0, 0
		removeGroupSlots(c, old, func(items []menuItem) int {
			if step >= len(steps) {
				return 5
			}
			if step == 1 && !strings.Contains(items[0].title, "从 2 个组移除") {
				t.Fatal(items)
			}
			if step == 4 && (!items[7].checked || !items[8].checked) {
				t.Fatal("lost selection")
			}
			i := steps[step]
			step++
			return i
		}, nil, func(_, body string, _ uintptr) bool {
			confirms++
			if !strings.Contains(body, "F5 第 3 组") {
				t.Fatal(body)
			}
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if e.op != "removeAcrossGroups" || len(e.groupSlots) != 1 || e.groupSlots["spare"].index != 1 {
				t.Fatal(e)
			}
		})
		if confirms != 1 || (saves == 1) != (mode == "save") {
			t.Fatal(mode, confirms, saves)
		}
	}
}

func TestLineBrowserFixedAcrossGroupsWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, _, target, _ := groupSlotsFixture(t)
	for _, mode := range []string{"save", "cancel", "stale", "quit"} {
		tray = saved
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		steps := []int{3, 0, 2, 4}
		step, saves, confirms := 0, 0, 0
		fixGroupSlots(c, target, func(items []menuItem) int {
			if step >= len(steps) {
				return 5
			}
			if step == 1 && !strings.Contains(items[0].title, "2 个组固定使用") {
				t.Fatal(items)
			}
			i := steps[step]
			step++
			return i
		}, nil, func(_, body string, _ uintptr) bool {
			confirms++
			if !strings.Contains(body, "1 个组将关闭自动选择") {
				t.Fatal(body)
			}
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			if mode == "quit" {
				tray.quitting = true
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if e.op != "fixAcrossGroups" || len(e.groupSlots) != 2 || e.groupSlots["spare"].index != 1 || !e.groupSlots["auto"].automatic {
				t.Fatal(e)
			}
		})
		if confirms != 1 || (saves == 1) != (mode == "save") {
			t.Fatal(mode, confirms, saves)
		}
	}
}

func TestGroupBrowserAutomaticGroupsWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, _, _, _ := groupSlotsFixture(t)
	for _, mode := range []string{"save", "cancel", "stale"} {
		tray = saved
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		step, saves, confirms := 0, 0, 0
		restoreAutomaticGroups(c, c.groupBrowserRows(), func(items []menuItem) int {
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
		}, func(string) string { return "#5" }, func(_, body string, _ uintptr) bool {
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
			if e.op != "automaticGroups" || len(e.groupSlots) != 1 || e.groupSlots["g"].selected != "p" {
				t.Fatal(e)
			}
		})
		if confirms != 1 || (saves == 1) != (mode == "save") {
			t.Fatal(mode, confirms, saves)
		}
	}
}
