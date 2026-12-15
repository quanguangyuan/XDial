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

func TestCatalogSourceBlockerNavigationWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := ruleUseFixture()
	tray.catalog = c
	tray.quitting = false
	b := sourceBlockers{{title: "F3 #1", lineUses: []lineUse{{label: "下载线路"}}}, {title: "F8 #1", ruleID: "east"}}
	for _, stale := range []bool{true, false} {
		current := true
		step := 0
		got := chooseSourceBlocker(c, b, func() bool { return current }, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				return 2
			case 2:
				if !items[4].disabled {
					t.Fatal(items)
				}
				return 1
			case 3:
				return 3
			case 4:
				return 2
			case 5:
				if len(items) != 5 || !strings.Contains(items[4].title, "映射 3") {
					t.Fatal(items)
				}
				current = !stale
				return 4
			default:
				t.Fatal(step)
				return -1
			}
		}, func(string) string { return "映射 3" })
		if step != 5 || stale && got.kind != "" || !stale && (got.kind != "mapping" || got.owner != "a" || got.index != 2) {
			t.Fatal(stale, got, step)
		}
	}
}
