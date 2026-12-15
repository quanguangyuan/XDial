package main

import "testing"

func TestLineBrowserIndependentFilters(t *testing.T) {
	fields := []formField{{Label: "name"}, {FilterNext: true}, {Choices: []string{"F3 1 Same East", "F3 5 Same West", "Automatic"}}, {FilterNext: true}, {Choices: []string{"仅建组", "F2 4 Same East", "F2 6 Same West"}}}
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
	if scene.filterChoices("wEst f2") != -1 || len(scene.visible) != 1 {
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
	if line.filterChoices("west") != -1 || !line.selectVisible(0) || line.Selected != 1 {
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
	if filteredChoicesReady(fields[:4]) {
		t.Fatal("unpaired filter")
	}
}
