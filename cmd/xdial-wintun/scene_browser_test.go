package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestSceneBrowserEditOther(t *testing.T) {
	c, err := projectLibrary(editFixture)
	if err != nil {
		t.Fatal(err)
	}
	rows := c.sceneChoices()
	if len(rows) != 2 || !strings.Contains(rows[1].label, "Local") || !c.sceneAllowed("edit", "b") || c.sceneAllowed("remove", c.active) {
		t.Fatal(rows)
	}
	lib := editTestApply(t, editFixture, catalogEdit{op: "scene", id: rows[1].id, name: "Office", lineID: "free"})
	updated, err := projectLibrary(lib)
	if err != nil || updated.active != "a" || !updated.automatic || updated.scene("b").bindings != 1 || updated.scene("b").defaultID != "free" || !strings.Contains(lib, "futureBinding") || !strings.Contains(lib, "match_ssids") {
		t.Fatal("inactive edit changed runtime selection or bindings", err)
	}
	hits := filterMembers(updated.sceneChoices(), "OFFICE free", nil, false)
	if len(hits) != 1 || hits[0].ordinal != 2 || strings.Contains(fmt.Sprint(hits), "one.invalid") {
		t.Fatal(hits)
	}
}
func TestSceneBrowserSource(t *testing.T) {
	lib := strings.Replace(editFixture, "\"profiles\":[", "\"profiles\":["+editRemote+",", 1)
	lib = strings.Replace(lib, "\"b\":\"local\"", "\"b\":\"remote\"", 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	if !c.sceneAllowed("select", "b") || c.sceneAllowed("edit", "b") || c.sceneAllowed("remove", "b") || strings.Contains(fmt.Sprint(c.sceneChoices()), "SENSITIVE") {
		t.Fatal("subscription access")
	}
}

func routingSceneFixture(t *testing.T) (string, catalog) {
	t.Helper()
	lib := strings.Replace(editFixture, `"profiles":[`, `"profiles":[{"id":"west","name":"West","profile":{"profile_id":"west","lines":[]}},`, 1)
	lib = strings.Replace(lib, `"b":"local"`, `"b":"west"`, 1)
	lib = strings.Replace(lib, `"name":"B"`, `"name":"A"`, 1)
	c, err := projectLibrary(lib)
	if err != nil || len(c.scenes) != 2 || c.scenes[0].name != c.scenes[1].name {
		t.Fatal("same-name projection", err)
	}
	return lib, c
}

func TestSceneBrowserRouting(t *testing.T) {
	lib, c := routingSceneFixture(t)
	rows := filterMembers(c.sceneChoices(), "west DIRECT", nil, false)
	if len(rows) != 1 || rows[0].ordinal != 2 || rows[0].id != "b" {
		t.Fatal(rows)
	}
	edit := catalogEdit{op: "setBinding", id: rows[0].id, ruleID: "r", lineID: "free"}
	updated := editTestApply(t, lib, edit)
	after, err := projectLibrary(updated)
	if err != nil || after.active != "a" || !after.automatic || len(after.mappings["a"].bindings) != 0 || after.mappings["b"].bindings[0].line != "free" || !strings.Contains(updated, "futureBinding") {
		t.Fatal("wrong scene or selection changed", err)
	}
	remote := strings.Replace(lib, `"name":"West"`, `"name":"West","source":{"url":"https://source.invalid/SENSITIVE"}`, 1)
	subscribed, err := projectLibrary(remote)
	if err != nil || !subscribed.mappings["b"].remote || len(filterMembers(subscribed.sceneChoices(), "west 订阅只读", nil, false)) != 1 || strings.Contains(fmt.Sprint(subscribed.sceneChoices()), "SENSITIVE") {
		t.Fatal("subscription label", err)
	}
	editTestReject(t, remote, edit)
}
