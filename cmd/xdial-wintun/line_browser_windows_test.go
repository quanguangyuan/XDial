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
	}, func(string) string { return "vpn free" })
	if step != 6 || tray.session != (traySession{}) {
		t.Fatal(step)
	}
	l := c.line("free")
	if lineActions(l, false)[3].disabled {
		t.Fatal("unused VPN blocked")
	}
	l.refs = 1
	if !lineActions(l, false)[3].disabled {
		t.Fatal("referenced VPN deletable")
	}
	l.remote = true
	if len(lineActions(l, false)) != 2 {
		t.Fatal("editable subscription")
	}
	browseLines(c, false, func([]menuItem) int { tray.catalog.revision[0] ^= 1; return 1 }, func(string) string { t.Fatal("stale selection"); return "" })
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
			if len(items) != 5 || !strings.Contains(items[2].title, "来源 Local") || items[2+i].disabled {
				t.Fatal(items)
			}
			return 2 + i
		})
		if got != want {
			t.Fatal(got)
		}
	}
	if chooseLineUse(c, c.line("direct"), func(items []menuItem) int { return len(items) - 1 }).kind != "" {
		t.Fatal("opened download")
	}
	if chooseLineUse(c, l, func([]menuItem) int { tray.phase = trayIdle; return 2 }).kind != "" {
		t.Fatal("phase changed")
	}
	if chooseLineUse(c, l, func([]menuItem) int { tray.catalog.revision[0]++; return 3 }).kind != "" {
		t.Fatal("stale navigation")
	}
}
