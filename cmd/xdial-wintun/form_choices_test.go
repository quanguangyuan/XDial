package main

import "testing"

func TestLineBrowserIndependentFilters(t *testing.T) {
	fields := []formField{{Label: "name"}, {FilterNext: true}, {ordinals: []int{1, 5, 0}, Choices: []string{"F3 1 Same East", "F3 5 Same West", "Automatic"}}, {FilterNext: true}, {ordinals: []int{0, 4, 6}, Choices: []string{"仅建组", "F2 4 Same East", "F2 6 Same West"}}}
	line, scene := &fields[2], &fields[4]
	check := func(want bool) {
		t.Helper()
		if filteredChoicesReady(fields) != want {
			t.Fatal("incorrect review state", line, scene)
		}
	}
	check(false)
	line.filterChoices("")
	check(false)
	scene.filterChoices("")
	check(true)
	if scene.filterChoices("第 6 项 wEst f2") != -1 || len(scene.visible) != 1 {
		t.Fatal("search selected scene")
	}
	check(false)
	line.filterChoices("east")
	check(false)
	if !scene.selectVisible(0) || scene.Selected != 2 {
		t.Fatal("wrong scene")
	}
	check(true)
	line.filterChoices("missing")
	check(false)
	scene.filterChoices(" ")
	check(false)
	if line.selectVisible(0) || scene.selectVisible(-1) || scene.selectVisible(3) {
		t.Fatal("invalid selection")
	}
	if line.filterChoices("#5 west") != -1 || !line.selectVisible(0) || line.Selected != 1 {
		t.Fatal("wrong outlet")
	}
	check(true)
	scene.filterChoices("east")
	line.filterChoices("auto")
	check(false)
	if scene.filterChoices("") != 2 {
		t.Fatal("scene lost")
	}
	check(false)
	if line.filterChoices("") != 1 || scene.Selected != 2 {
		t.Fatal("outlet lost")
	}
	check(true)
	line.filterChoices("#0")
	scene.filterChoices("#0")
	if len(line.visible) != 0 || len(scene.visible) != 0 {
		t.Fatal("unnumbered actions matched an ordinal")
	}
	line.filterChoices("#5")
	scene.filterChoices("第6项")
	check(true)
	if filteredChoicesReady(fields[:4]) {
		t.Fatal("unpaired filter")
	}
}

func TestLineBrowserNumberedOutletForm(t *testing.T) {
	c := catalog{lines: []lineRow{{id: "first", name: "Same #3", enabled: true}, {id: "off", name: "Same"}, {id: "last", name: "Same #3", enabled: true}}}
	rows := c.outletChoices("")
	fields := outletFields(formField{}, "出口", rows, "first", false)
	f := &fields[2]
	for _, q := range []string{"#2", "#0", "#1,", "#3,0", "#3 missing", "第3项条"} {
		if f.filterChoices(q) != -1 || len(f.visible) != 0 || f.selectVisible(0) || filteredChoicesReady(fields) {
			t.Fatal(q, f)
		}
	}
	if f.filterChoices("#3 SAME") != -1 || len(f.visible) != 1 || filteredChoicesReady(fields) || f.Selected != 0 {
		t.Fatal("filter changed selection")
	}
	if !f.selectVisible(0) || rows[f.Selected].id != "last" || !filteredChoicesReady(fields) {
		t.Fatal("wrong outlet")
	}
	if f.filterChoices("＃3，1") != 1 || len(f.visible) != 2 || f.filterChoices("第 3 条") != 0 || f.filterChoices("") != 1 {
		t.Fatal("lost original ordinal")
	}
	f.ordinals = []int{1}
	if f.filterChoices("#1") != -1 || len(f.visible) != 0 {
		t.Fatal("stale ordinal data")
	}
}
