package main

import (
	"strings"
	"testing"
)

func TestTrayLineBrowser(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	tray.catalog = c
	step := 0
	browseLines(c, true, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			if !items[3].disabled {
				t.Fatal("offered add while locked")
			}
			return 1
		case 2:
			if len(items) != 8 || !strings.Contains(items[7].title, "Free") {
				t.Fatal(items)
			}
			return 7
		case 3:
			if len(items) != 2 {
				t.Fatal("offered changes while locked")
			}
			return 0
		case 4:
			if !strings.Contains(items[0].title, "Free") || !strings.Contains(items[2].title, "暂无") {
				t.Fatal(items)
			}
			return 1
		case 5:
			if len(items) != 8 {
				t.Fatal("lost search")
			}
			return 2
		case 6:
			if len(items) != 7+len(c.lines) {
				t.Fatal("reset failed")
			}
			return -1
		}
		t.Fatal("unexpected action")
		return -1
	}, func(string) string { return "vpn free" }, nil)
	if step != 6 || tray.session != (traySession{}) {
		t.Fatal(step)
	}
	l := c.line("free")
	if lineActions(l, false)[4].disabled {
		t.Fatal("unused VPN blocked")
	}
	l.refs = 1
	if !lineActions(l, false)[4].disabled {
		t.Fatal("referenced VPN deletable")
	}
	l.remote = true
	if len(lineActions(l, false)) != 3 || lineActions(l, false)[2].disabled {
		t.Fatal("editable subscription")
	}
	browseLines(c, false, func([]menuItem) int { tray.catalog.revision[0] ^= 1; return 1 }, func(string) string { t.Fatal("stale selection"); return "" }, nil)
}

func TestTrayLineUse(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	_, c := lineBrowserGroupFixture(t)
	tray.catalog = c
	tray.phase = trayOnline
	l := c.line("g")
	for i, want := range c.lineUses[l.id] {
		got := chooseLineUse(c, l, func(items []menuItem) int {
			if len(items) != 7 || !strings.Contains(items[4].title, "来源 Local") || items[4+i].disabled {
				t.Fatal(items)
			}
			return 4 + i
		})
		if got != want {
			t.Fatal(got)
		}
	}
	if chooseLineUse(c, c.line("direct"), func(items []menuItem) int { return len(items) - 1 }).kind != "" {
		t.Fatal("opened download")
	}
	if chooseLineUse(c, l, func([]menuItem) int { tray.phase = trayIdle; return 4 }).kind != "" {
		t.Fatal("phase changed")
	}
	if chooseLineUse(c, l, func([]menuItem) int { tray.catalog.revision[0]++; return 5 }).kind != "" {
		t.Fatal("stale navigation")
	}
}

func TestTrayLineScene(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range c.lines {
		if l.id == "free" || l.id == "q" {
			c.lines[i].name = "Same"
		}
	}
	for _, mode := range []string{"save", "cancel", "stale", "online", "switch"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		step, forms, saves := 0, 0, 0
		browseLines(c, false, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				return 1
			case 2:
				if len(items) != 8 || !strings.Contains(items[7].title, "Same") {
					t.Fatal(items)
				}
				return 7
			case 3:
				if !strings.Contains(items[2].title, "新建场景") || items[2].disabled {
					t.Fatal(items)
				}
				if mode == "stale" {
					tray.catalog.revision[0]++
				}
				if mode == "online" {
					tray.phase = trayOnline
				}
				return 2
			}
			t.Fatal("unexpected menu")
			return -1
		}, func(string) string { return "Same VPN" }, func(sc sceneRow) {
			if sc.id != "" || sc.defaultID != "free" {
				t.Fatal("wrong filtered outlet")
			}
			editSceneForm(c, sc, func(_ uintptr, _, _ string, f []formField) bool {
				forms++
				if len(f) != 4 || f[3].Selected != 1 || c.outletChoices("")[f[2].Selected].id != "free" {
					t.Fatal("wrong initial selection")
				}
				if mode == "cancel" {
					return false
				}
				if mode == "switch" {
					f[3].Selected = 0
				}
				f[0].Value = "New"
				return true
			}, func(body string) bool {
				if !strings.Contains(body, "Same") || strings.Contains(body, ".invalid") {
					t.Fatal(body)
				}
				return true
			}, func(e catalogEdit) error {
				saves++
				if e.id != "" || e.lineID != "free" || e.previousLineID != "" || e.keepSelection != (mode == "save") {
					t.Fatal("wrong scene edit")
				}
				return nil
			})
		})
		if step != 3 || (forms == 1) != (mode != "stale" && mode != "online") || (saves == 1) != (mode == "save" || mode == "switch") {
			t.Fatal(mode, step, forms, saves)
		}
	}
	for _, l := range []lineRow{c.line("off"), {id: "empty", enabled: true, emptyGroup: true}, {}} {
		if !lineActions(l, false)[2].disabled {
			t.Fatal("unavailable outlet")
		}
	}
}
