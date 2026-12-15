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
