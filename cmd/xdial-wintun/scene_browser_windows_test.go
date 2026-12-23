package main

import (
	"strings"
	"testing"
)

func TestTraySceneBrowser(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, err := projectLibrary(editFixture)
	if err != nil {
		t.Fatal(err)
	}
	c.scenes[0].name = "Same"
	c.scenes[1].name = "Same"
	m := c.mappings["b"]
	m.source = "West"
	c.mappings["b"] = m
	tray.catalog = c
	step := 0
	choice := chooseScene(c, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 1
		case 2:
			return 4
		case 3:
			if len(items) != 6 || !strings.HasPrefix(items[5].title, "2.") {
				t.Fatal(items)
			}
			return 5
		}
		t.Fatal("unexpected step")
		return -1
	}, func(string) string { return "same west" })
	if choice.op != "edit" || choice.scene.id != "b" || tray.catalog.active != "a" || !tray.catalog.automatic {
		t.Fatal(choice)
	}
	if chooseScene(c, func([]menuItem) int { tray.catalog.revision[0]++; return 7 }, nil).op != "" {
		t.Fatal("stale selection")
	}
	tray.catalog = c
	tray.phase = trayOnline
	if chooseScene(c, func([]menuItem) int { t.Fatal("connected edit"); return -1 }, nil).op != "" {
		t.Fatal("online selection")
	}
}

func TestTraySceneMove(t *testing.T) {
	c, err := projectLibrary(editFixture)
	if err != nil {
		t.Fatal(err)
	}
	e, ok := chooseSceneMove(c, "b", func(items []menuItem) int {
		if !items[2].disabled || !strings.Contains(items[1].title, "第 1 项") {
			t.Fatal(items)
		}
		return 1
	})
	if !ok || e.op != "sceneUp" || e.index != 1 || e.id != "b" {
		t.Fatal(e)
	}
	c.mappings["a"] = mappingRow{remote: true}
	if _, ok := chooseSceneMove(c, "b", func([]menuItem) int { return 1 }); ok {
		t.Fatal("subscription displaced")
	}
}

func TestTrayRoutingScene(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	_, c := routingSceneFixture(t)
	tray.catalog = c
	tray.phase = trayOnline
	step := 0
	got := chooseRoutingScene(c, "只读", false, func(items []menuItem) int {
		step++
		switch step {
		case 1, 3:
			if len(items) != 6 || !items[4].checked || items[5].checked || !items[2].disabled {
				t.Fatal(items)
			}
			return 1
		case 2:
			if len(items) != 5 || !items[4].disabled || items[2].disabled {
				t.Fatal(items)
			}
			return 2
		case 4:
			if len(items) != 5 || !strings.HasPrefix(items[4].title, "2.") || !strings.Contains(items[4].title, "West") || items[4].checked {
				t.Fatal(items)
			}
			return 4
		}
		t.Fatal("extra menu")
		return -1
	}, func(string) string {
		if step == 1 {
			return "missing"
		}
		return "west"
	})
	if got.op != "mapping" || got.scene.id != "b" || tray.catalog.active != "a" || !tray.catalog.automatic {
		t.Fatal(got)
	}
	for _, op := range []string{"plan", "compare"} {
		step = 0
		got = chooseRoutingScene(c, "离线", true, func(items []menuItem) int {
			step++
			if step == 1 {
				return 1
			}
			if len(items) != 6 || !strings.HasPrefix(items[5].title, "2.") {
				t.Fatal(items)
			}
			if step == 2 || (step == 3 && op == "plan") {
				return 3
			}
			return 5
		}, func(string) string { return "west" })
		if got.op != op || got.scene.id != "b" {
			t.Fatal(got)
		}
	}
	if chooseRoutingScene(c, "hint", false, func([]menuItem) int { tray.catalog.revision[0]++; return 4 }, nil).op != "" {
		t.Fatal("stale scene")
	}
	tray.catalog = c
	if chooseRoutingScene(c, "hint", false, func([]menuItem) int { tray.phase = trayIdle; return 4 }, nil).op != "" {
		t.Fatal("read-only selection became editable")
	}
}

func TestTraySceneFormPreview(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	tray.catalog = c
	tray.phase = trayIdle
	tray.quitting = false
	sc := c.scene("b")
	forms, checks, saves := 0, 0, 0
	form := func(_ uintptr, _, _ string, fields []formField) bool {
		forms++
		if forms == 1 {
			fields[0].Value = "Office"
			fields[1].Value = "Free"
			for i, r := range c.outletChoices(sc.defaultID) {
				if r.id == "free" {
					fields[2].Selected = i
				}
			}
		} else if fields[0].Value != "Office" || fields[1].Value != "Free" || !strings.Contains(fields[2].Choices[fields[2].Selected], "Free") {
			t.Fatal("lost draft")
		}
		return true
	}
	save := func(e catalogEdit) error {
		if e.name != "Office" || e.lineID != "free" || e.previousLineID != "direct" || e.id != "b" {
			t.Fatal("wrong draft")
		}
		saves++
		return nil
	}
	editSceneForm(c, sc, form, func(body string) bool {
		checks++
		if checks > 2 || !strings.Contains(body, "原默认出口　F3 第") || !strings.Contains(body, "新默认出口　F3 第") || !strings.Contains(body, "Office") || !strings.Contains(body, "Free") || strings.Contains(body, ".invalid") {
			t.Fatal("unexpected confirmation")
		}
		return checks == 2
	}, save)
	if forms != 2 || checks != 2 || saves != 1 {
		t.Fatal(forms, checks, saves)
	}
	forms = 0
	editSceneForm(c, sc, form, func(string) bool { tray.catalog.revision[0]++; return true }, save)
	if saves != 1 {
		t.Fatal("stale save")
	}
	tray.catalog = c
	for _, locked := range []bool{false, true} {
		sc.subscriptionDefault = locked
		editSceneForm(c, sc, func(_ uintptr, _, _ string, f []formField) bool {
			if (len(f) == 2) != locked || f[len(f)-1].Label != "图标" {
				t.Fatal("wrong default access")
			}
			f[0].Value = "New"
			return true
		}, nil, func(e catalogEdit) error {
			if e.name != "New" || e.lineID != "direct" {
				t.Fatal("rename changed default")
			}
			saves++
			return nil
		})
	}
	if saves != 3 {
		t.Fatal(saves)
	}
}

func TestTrayNewScenePreview(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"cancel", "stale", "create", "select"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		forms, saves, checks := 0, 0, 0
		editSceneForm(c, sceneRow{}, func(_ uintptr, _, _ string, f []formField) bool {
			forms++
			if len(f) != 5 || f[3].Label != "保存后" || f[4].Label != "图标" {
				t.Fatal("missing selection or icon choice")
			}
			if forms == 1 {
				if f[3].Selected != 0 {
					t.Fatal("changed default")
				}
				f[0].Value = "New"
				f[1].Value = "Free"
				for j, r := range c.outletChoices("") {
					if r.id == "free" {
						f[2].Selected = j
					}
				}
				if mode != "select" {
					f[3].Selected = 1
				}
				return true
			}
			if mode != "cancel" || f[3].Selected != 1 || f[0].Value != "New" || f[1].Value != "Free" {
				t.Fatal("lost draft")
			}
			return false
		}, func(body string) bool {
			checks++
			if !strings.Contains(body, "新场景单目标 VPN") || !strings.Contains(body, "Free") {
				t.Fatal(body)
			}
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			return mode != "cancel"
		}, func(e catalogEdit) error {
			saves++
			if e.id != "" || e.name != "New" || e.lineID != "free" || e.keepSelection != (mode == "create") {
				t.Fatal("wrong save")
			}
			return nil
		})
		want := 0
		if mode == "create" || mode == "select" {
			want = 1
		}
		if checks != 1 || saves != want || (forms == 2) != (mode == "cancel") {
			t.Fatal(mode, forms, checks, saves)
		}
	}
}

func TestTraySceneRemoval(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	_, c := routingSceneFixture(t)
	for _, mode := range []string{"cancel", "stale", "online", "quit", "save"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		checks, saves := 0, 0
		reviewSceneRemoval(c, "b", func(body string) bool {
			checks++
			if !strings.Contains(body, "F2 第 2 项") || !strings.Contains(body, "West") {
				t.Fatal(body)
			}
			switch mode {
			case "stale":
				tray.catalog.revision[0]++
			case "online":
				tray.phase = trayOnline
			case "quit":
				tray.quitting = true
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if e.op != "removeScene" || e.id != "b" {
				t.Fatal("wrong scene")
			}
		})
		want := 0
		if mode == "save" {
			want = 1
		}
		if checks != 1 || saves != want {
			t.Fatal(mode, checks, saves)
		}
	}
}

func TestSceneBrowserStructuredWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, err := projectLibrary(editTestApply(t, routeFixture(t), catalogEdit{op: "defaultOutlet", id: "b", previousLineID: "direct", lineID: "free"}))
	if err != nil {
		t.Fatal(err)
	}
	tray.catalog = c
	tray.phase = trayIdle
	tray.quitting = false
	search := func(string) string { return "来源=本地 默认=vpn VPN=可拨" }
	step := 0
	choice := chooseScene(c, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 1
		case 2:
			return 4
		case 3:
			if len(items) != 6 || !strings.HasPrefix(items[5].title, "2.") {
				t.Fatal(items)
			}
			return 5
		}
		return -1
	}, search)
	if choice.scene.id != "b" || choice.op != "edit" || tray.catalog.active != "a" {
		t.Fatal(choice)
	}
	step = 0
	choice = chooseRoutingScene(c, "test", false, func(items []menuItem) int {
		step++
		if step == 1 {
			return 1
		}
		if len(items) != 5 || !strings.HasPrefix(items[4].title, "2.") {
			t.Fatal(items)
		}
		return 4
	}, search)
	if choice.scene.id != "b" || choice.op != "mapping" || tray.catalog.active != "a" {
		t.Fatal(choice)
	}
}
