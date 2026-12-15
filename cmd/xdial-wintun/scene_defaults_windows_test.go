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
			if !strings.Contains(body, "F2 第 2 项") || strings.Contains(body, "F2 第 1 项") {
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
