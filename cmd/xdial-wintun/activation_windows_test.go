package main

import (
	"strings"
	"testing"
)

func TestTrayActivationBrowser(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	_, c := routingSceneFixture(t)
	c.scenes[1].activation = activationSummary{wifi: 2, conflicts: 1, regions: 1}
	tray.phase = trayIdle
	tray.catalog = c
	step := 0
	choice := chooseActivation(c, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			if len(items) != 11 || !items[9].checked || items[10].checked || !items[7].disabled {
				t.Fatal(items)
			}
			return 6
		case 2:
			if len(items) != 10 || !items[6].checked {
				t.Fatal(items)
			}
			return 4
		case 3:
			if len(items) != 10 || !strings.HasPrefix(items[9].title, "2.") || !strings.Contains(items[9].title, "Wi-Fi 重复 1 项") {
				t.Fatal(items)
			}
			return 9
		}
		t.Fatal("extra menu")
		return -1
	}, func(string) string { return "West" })
	if choice.op != "edit" || choice.scene.id != "b" {
		t.Fatal(choice)
	}
	at := func(index int) string { return chooseActivation(c, func([]menuItem) int { return index }, nil).op }
	c.mappings["b"] = mappingRow{remote: true}
	if at(10) != "" || at(1) != "toggle" || at(3) != "simulate" || at(7) != "" {
		t.Fatal("subscription or controls")
	}
	tray.phase = trayOnline
	if at(9) != "" || at(1) != "" || at(2) != "" {
		t.Fatal("connected mutation")
	}
	if chooseActivation(c, func([]menuItem) int { tray.catalog.revision[0]++; return 3 }, nil).op != "" {
		t.Fatal("stale action")
	}
}
