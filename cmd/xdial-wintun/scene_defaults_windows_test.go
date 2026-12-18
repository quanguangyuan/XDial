package main

import (
	"strings"
	"testing"
)

func TestLineBrowserSceneDefaultsWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, _, target := sceneDefaultsFixture(t)
	for _, mode := range []string{"save", "revision", "directory", "cancel", "quit"} {
		tray = saved
		tray.phase = trayIdle
		tray.catalog = c
		tray.quitting = false
		steps := []int{3, 0, 2, 3, 7, 0}
		step, saves, confirms := 0, 0, 0
		changeSceneDefaults(c, target, func(items []menuItem) int {
			if step >= len(steps) {
				return 5
			}
			if step == 1 && !strings.Contains(items[0].title, "2 个场景") {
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
			if !strings.Contains(body, "新增 VPN 1 个 · #2") || !strings.Contains(body, "F2 第 2 项") || strings.Contains(body, "F2 第 1 项") {
				t.Fatal(body)
			}
			switch mode {
			case "revision":
				tray.catalog.revision[0]++
			case "directory":
				tray.options.dir += "changed"
			case "quit":
				tray.quitting = true
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if len(e.sceneDefaults) != 1 || e.sceneDefaults["b"] != "direct" {
				t.Fatal(e)
			}
		})
		if step != len(steps) || confirms != 1 || (saves == 1) != (mode == "save") {
			t.Fatal(mode, step, saves, confirms)
		}
	}
}

func TestLineBrowserSceneDefaultFiltersWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, _, target := sceneDefaultsFixture(t)
	tray.phase = trayIdle
	tray.catalog = c
	tray.quitting = false
	queries := []string{"#2 来源=本地 映射=有", "默认=直连 映射=无"}
	actions := []int{1, 3, 1, 3, 2, 0, 2, 4}
	step, searches, saves := 0, 0, 0
	changeSceneDefaults(c, target, func(items []menuItem) int {
		if step >= len(actions) {
			t.Fatal(items)
		}
		switch step {
		case 1, 3:
			if len(items) != 8 || !strings.HasPrefix(items[7].title, map[int]string{1: "2.", 3: "1."}[step]) {
				t.Fatal(items)
			}
		case 5:
			if len(items) != 9 || !items[2].checked || !items[7].checked || !items[8].checked {
				t.Fatal(items)
			}
		}
		i := actions[step]
		step++
		return i
	}, func(prev string) string {
		if searches >= len(queries) || searches > 0 && prev != queries[searches-1] {
			t.Fatal(prev)
		}
		searches++
		return queries[searches-1]
	}, func(_, body string, _ uintptr) bool {
		return strings.Contains(body, "2 个场景") && strings.Contains(body, "新增 VPN 2 个 · #1 #2")
	}, func(e catalogEdit) {
		saves++
		if len(e.sceneDefaults) != 2 || e.sceneDefaults["a"] != "direct" || e.sceneDefaults["b"] != "direct" || e.lineID != target.id {
			t.Fatal(e)
		}
	})
	if step != len(actions) || searches != 2 || saves != 1 {
		t.Fatal(step, searches, saves)
	}
	c.scenes[1].subscriptionDefault = true
	tray.catalog = c
	step = 0
	ids := reviewBatch(c.sceneDefaultOptions(target), func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 6
		case 2:
			return 1
		case 3:
			if len(items) != 8 || !items[3].disabled || !items[7].disabled || !strings.Contains(items[7].title, "订阅默认出口只读") {
				t.Fatal(items)
			}
			return 3
		}
		return -1
	}, func(string) string { return "默认=订阅" }, nil, "")
	if step != 3 || len(ids) != 0 {
		t.Fatal(step, ids)
	}
}
