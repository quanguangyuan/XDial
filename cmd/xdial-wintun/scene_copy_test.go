package main

import (
	"strings"
	"testing"
)

func TestSceneCopyIndependent(t *testing.T) {
	lib := editTestApply(t, editFixture, catalogEdit{op: "copyScene", id: "b", name: " Work "})
	p := editTestProfile(t, lib)
	if len(p.Scenarios) != 3 || p.ActiveScenarioID != "a" || len(p.Lines) != len(editTestProfile(t, editFixture).Lines) {
		t.Fatal("changed selection or resources")
	}
	sc := p.Scenarios[2]
	if sc.ID == "b" || sc.Name != "Work" || sc.DefaultLineID != "direct" || len(sc.MatchSSIDs) != 0 || len(sc.Bindings) != 1 || sc.Bindings[0].LineID != "other" || strings.Count(lib, "futureBinding") != 2 || strings.Count(lib, "futureScene") != 1 {
		t.Fatal("incomplete or excessive copy")
	}
	c, err := projectLibrary(lib)
	if err != nil || !c.automatic || c.mappings[sc.ID].source != "Local" || c.line("other").refs != 2 {
		t.Fatal("projection mismatch", err)
	}
	lib = editTestApply(t, lib, catalogEdit{op: "setBinding", id: sc.ID, index: 0, ruleID: "r", lineID: "free"})
	updated := editTestProfile(t, lib)
	if updated.Scenarios[1].Bindings[0].LineID != "other" || updated.Scenarios[2].Bindings[0].LineID != "free" {
		t.Fatal("copy mutated original")
	}
}
func TestSceneCopyReject(t *testing.T) {
	for _, name := range []string{" ", " b ", "A", "bad\nname"} {
		editTestReject(t, editFixture, catalogEdit{op: "copyScene", id: "b", name: name})
	}
	remote := strings.Replace(editFixture, "\"profiles\":[", "\"profiles\":["+editRemote+",", 1)
	remote = strings.Replace(remote, "\"b\":\"local\"", "\"b\":\"remote\"", 1)
	for _, id := range []string{"b", "missing", ""} {
		editTestReject(t, remote, catalogEdit{op: "copyScene", id: id, name: "Work"})
	}
}
