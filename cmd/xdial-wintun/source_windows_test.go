package main

import (
	"strings"
	"testing"
)

func TestCatalogSourceMenuWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := catalog{editorID: "a", editor: "Same", sources: []sourceRow{{ID: "a", Name: "Same"}, {ID: "b", Name: "Same", Remote: true}}}
	for _, mode := range []string{"save", "phase", "quit", "revision", "dir", "cancel"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		tray.options.dir = "synthetic"
		tray.previewLocked = false
		steps, reviews, saves := 0, 0, 0
		chooseSource(c, func(items []menuItem) int {
			steps++
			if steps == 1 {
				if !items[3].checked || !items[3].disabled {
					t.Fatal(items)
				}
				return 1
			}
			if len(items) != 4 || !strings.HasPrefix(items[3].title, "2.") {
				t.Fatal(items)
			}
			if steps > 2 {
				return -1
			}
			return 3
		}, func(string) string { return "#2" }, func(body string) bool {
			reviews++
			if !strings.Contains(body, "订阅来源只读") {
				t.Fatal(body)
			}
			switch mode {
			case "phase":
				tray.phase = trayFailed
			case "quit":
				tray.quitting = true
			case "revision":
				tray.catalog.revision[0]++
			case "dir":
				tray.options.dir = ""
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if e.id != "b" || e.index != 1 || e.op != "selectSource" {
				t.Fatal(e)
			}
		})
		if reviews != 1 || mode == "save" && saves != 1 || mode != "save" && saves != 0 {
			t.Fatal(mode, reviews, saves)
		}
	}
}
