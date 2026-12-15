package main

import (
	"strings"
	"testing"
)

func TestTrayMappingBrowser(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := catalog{}
	tray.catalog = c
	rows := []memberChoice{{"a", "First", 1}, {"b", "Hidden", 2}, {"a", "Last", 3}}
	step := 0
	i := chooseMapping(c, rows, "test", false, false, func(items []menuItem) int {
		step++
		if step == 1 {
			return 1
		}
		if step != 2 || len(items) != 6 || !strings.HasPrefix(items[5].title, "3.") {
			t.Fatal(items)
		}
		return 5
	}, func(string) string { return "last" })
	if i != 2 {
		t.Fatal(i)
	}
	body := mappingConfirmation("demo", rows, i, 1)
	if !strings.Contains(body, "Hidden") || !strings.Contains(body, "Last") || strings.Contains(body, "First") {
		t.Fatal(body)
	}
	if chooseMapping(c, rows, "test", false, true, func([]menuItem) int { return 3 }, nil) != -1 {
		t.Fatal("add in interleaved mode")
	}
	if chooseMapping(c, rows, "test", true, true, func([]menuItem) int { return 5 }, nil) != -1 {
		t.Fatal("locked edit")
	}
	if chooseMapping(c, rows, "test", false, false, func([]menuItem) int { tray.catalog.revision[0]++; return 5 }, nil) != -1 {
		t.Fatal("stale choice")
	}
}

func TestTrayMappingBatch(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	sc := sceneRow{id: "s"}
	c := catalog{}
	c.mappings = map[string]mappingRow{"s": {interleaved: true, bindings: []bindingRow{{"r", "east", 1}, {"x", "west", 0}, {"r", "north", 1}}}}
	tray.catalog = c
	tray.phase = trayIdle
	all := []memberChoice{{"r", "First", 1}, {"x", "Middle", 2}, {"r", "Last", 3}}
	if chooseMapping(c, all, "scene", false, true, func([]menuItem) int { return 4 }, nil) != len(all)+1 {
		t.Fatal("interleaved outlet replacement")
	}
	if chooseMapping(c, all, "scene", true, true, func([]menuItem) int { return 4 }, nil) != -1 {
		t.Fatal("locked batch")
	}
	step := 0
	got := chooseBindingBatch(c, sc, all, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 2
		case 2:
			return 5
		case 3:
			return 3
		case 4:
			if items[9].checked || !items[11].checked {
				t.Fatal("duplicate rules aliased")
			}
			return 9
		case 5:
			return 4
		case 6:
			if len(items) != 11 || !items[9].checked || !items[10].checked {
				t.Fatal(items)
			}
			return 1
		}
		t.Fatal("extra menu")
		return -1
	}, func(string) string { return "last" })
	if len(got) != 2 || got[0] != (bindingTarget{0, "r", "east"}) || got[1] != (bindingTarget{2, "r", "north"}) {
		t.Fatal(got)
	}
	if chooseBindingBatch(c, sc, all, func([]menuItem) int { tray.catalog.revision[0]++; return 5 }, nil) != nil {
		t.Fatal("stale selection")
	}
	tray.catalog = c
	m := c.mappings["s"]
	m.remote = true
	c.mappings["s"] = m
	if chooseBindingBatch(c, sc, all, func([]menuItem) int { t.Fatal("subscription edit"); return -1 }, nil) != nil {
		t.Fatal("subscription")
	}
}
