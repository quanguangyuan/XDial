package main

import (
	"strings"
	"testing"
)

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

func TestCatalogSourceRenameWindows(t *testing.T) {
	for _, mode := range []string{"save", "invalid", "cancel", "unchanged", "stale", "remote"} {
		c := catalog{editorID: "b", sources: []sourceRow{{ID: "a", Name: "Same"}, {ID: "b", Name: "Same", Remote: mode == "remote"}}}
		valid := true
		forms, saves, reports := 0, 0, 0
		renameLocalSource(c, func() bool { return valid }, func(_ uintptr, _, hint string, fields []formField, _ string) bool {
			forms++
			if forms > 2 || !strings.Contains(hint, "第 2 项") || forms == 1 && fields[0].Value != "Same" {
				t.Fatal(mode, hint)
			}
			if mode == "invalid" && forms == 1 {
				fields[0].Value = " "
				return true
			}
			if mode != "unchanged" {
				fields[0].Value = " New "
			}
			valid = mode != "stale"
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if e.id != "b" || e.index != 1 || e.name != "New" || e.op != "renameSource" {
				t.Fatal(mode, e)
			}
		}, func(e error) {
			reports++
			if e != errSourceName {
				t.Fatal(e)
			}
		})
		if (mode == "save" || mode == "invalid") != (saves == 1) || saves > 1 || (reports == 1) != (mode == "invalid") || (forms == 0) != (mode == "remote") {
			t.Fatal(mode, forms, saves, reports)
		}
	}
}

func TestCatalogCreateSourceWindows(t *testing.T) {
	c := catalog{editorID: "remote", remoteEditor: true, sources: []sourceRow{{ID: "remote", Remote: true}}}
	for _, mode := range []string{"save", "cancel", "invalid", "stale"} {
		valid := true
		forms, reports, saves := 0, 0, 0
		createLocalSource(c, func() bool { return valid }, func(_ uintptr, _, hint string, f []formField, action string) bool {
			forms++
			if forms > 2 || !strings.Contains(hint, "第 2 项") || action != "新建并选用" || forms == 1 && f[0].Value != "" {
				t.Fatal(mode, hint)
			}
			if mode == "invalid" && forms == 1 {
				f[0].Value = "\u202e"
				return true
			}
			f[0].Value = " Local "
			valid = mode != "stale"
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if e.id != "remote" || e.op != "createSource" || e.index != 1 || e.name != "Local" {
				t.Fatal(e)
			}
		}, func(err error) {
			reports++
			if err != errSourceName {
				t.Fatal(err)
			}
		})
		if forms == 0 || saves > 1 || (saves == 1) != (mode == "save" || mode == "invalid") || (reports == 1) != (mode == "invalid") {
			t.Fatal(mode, saves, reports)
		}
	}
}

// The toolbar picker follows the Mac ProfileNavigation popover.
func TestChooseProfileWindows(t *testing.T) {
	c := catalog{editorID: "a", editor: "Local", sources: []sourceRow{{ID: "a", Name: "Local"}, {ID: "b", Name: "Sub", Remote: true}}}
	live := true
	current := func() bool { return live }
	var saved []catalogEdit
	save := func(e catalogEdit) { saved = append(saved, e) }
	var shown []menuItem
	choose := func(i int, fetching bool) string {
		return chooseProfile(c, fetching, func(items []menuItem) int { shown = items; return i }, current, save)
	}
	if got := choose(2, false); got != "" || len(saved) != 1 || saved[0].op != "selectSource" || saved[0].id != "b" || saved[0].index != 1 {
		t.Fatal(got, saved)
	}
	titles := []string{}
	for _, it := range shown {
		titles = append(titles, it.title)
	}
	want := []string{"选择配置", "Local", "Sub · 订阅", "修改「Local」…", "", "添加配置", "新建空白配置…", "从文件导入…", "从链接订阅…"}
	if strings.Join(titles, "|") != strings.Join(want, "|") || !shown[1].checked || shown[2].checked || !shown[0].disabled || !shown[5].disabled {
		t.Fatal(titles)
	}
	if choose(1, false) != "" || len(saved) != 1 {
		t.Fatal("choosing the edited configuration changes nothing")
	}
	for i, want := range map[int]string{3: "edit", 6: "create", 7: "import", 8: "subscribe"} {
		if got := choose(i, false); got != want {
			t.Fatal(i, got)
		}
	}
	if choose(8, true) != "" {
		t.Fatal("subscribing waits for a running download")
	}
	live = false
	if choose(2, false) != "" || len(saved) != 1 {
		t.Fatal("a stale picker saves nothing")
	}
}
