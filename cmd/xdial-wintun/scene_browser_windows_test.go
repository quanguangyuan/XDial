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
