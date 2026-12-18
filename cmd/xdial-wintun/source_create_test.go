package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/windowsdesktop"
)

func TestCatalogCreateSource(t *testing.T) {
	lib := strings.Replace(routeFixture(t), `"profiles":[`, `"profiles":[`+editRemote+",", 1)
	lib = editTestApply(t, lib, catalogEdit{op: "selectSource", id: "remote"})
	before, err := projectLibrary(lib)
	if err != nil || !before.remoteEditor {
		t.Fatal("fixture", err)
	}
	create := catalogEdit{op: "createSource", id: before.editorID, index: 2, name: " Local "}
	for _, bad := range []catalogEdit{{op: "createSource", id: "local", index: 2, name: "Local"}, {op: "createSource", id: "remote", index: 1, name: "Local"}, {op: "createSource", id: "remote", index: 2, name: " "}, {op: "createSource", id: "remote", index: 2, name: "SENSITIVE\u202e"}} {
		editTestReject(t, lib, bad)
	}
	keys := &windowsdesktop.MemoryKeys{}
	dir := t.TempDir()
	store, err := windowsdesktop.LoadOrCreate(dir, keys)
	if err != nil || store.Save(lib) != nil {
		t.Fatal("setup")
	}
	other, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = before.commit(store, create, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal("online", err)
	}
	c, err := before.commit(store, create, trayView{})
	if err != nil {
		t.Fatal(err)
	}
	id := c.editorID
	if len(c.sources) != 3 || c.remoteEditor || c.editor != "Local" || id == "local" || id == "" || c.sources[2] != (sourceRow{ID: id, Name: "Local"}) || !reflect.DeepEqual(c.sources[:2], before.sources) || !reflect.DeepEqual(c.scenes, before.scenes) || !reflect.DeepEqual(c.groups, before.groups) || !reflect.DeepEqual(c.lines, before.lines) || !reflect.DeepEqual(c.rules, before.rules) {
		t.Fatal("unexpected changes")
	}
	if _, err = before.commit(other, create, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal("conflict", err)
	}
	for _, e := range []catalogEdit{{op: "vpn", name: "Test", server: "new.invalid", enabled: true}, {op: "manualRule", name: "Rule", domains: "new.invalid", enabled: true}} {
		c, err = c.commit(store, e, trayView{})
		if err != nil {
			t.Fatal(e.op, err)
		}
	}
	reopened, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Text()
	if err != nil || c.checkSnapshot(got) != nil {
		t.Fatal("reopen")
	}
	editTestPreserved(t, got)
	var doc struct{ Profiles []editObject }
	if json.Unmarshal([]byte(got), &doc) != nil || len(doc.Profiles) != 3 || doc.Profiles[2]["baseline"] != nil || doc.Profiles[2]["source"] != nil {
		t.Fatal("unexpected import state")
	}
	after, err := projectLibrary(got)
	if err != nil || after.editorID != id || after.active != before.active || after.automatic != before.automatic || !reflect.DeepEqual(after.sources[:2], before.sources) || after.sources[2].Lines != 1 || after.sources[2].Rules != 1 || len(after.sourceResources(id, false)) != 1 || len(after.sourceResources(id, true)) != 1 {
		t.Fatal("wrong ownership", err)
	}
}
