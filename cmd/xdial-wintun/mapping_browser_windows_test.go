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
