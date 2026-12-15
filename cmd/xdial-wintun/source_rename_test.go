package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/windowsdesktop"
)

func TestCatalogRenameSource(t *testing.T) {
	remote := strings.Replace(editRemote, `"id":"remote"`, `"id":"remote","name":"Local"`, 1)
	lib := strings.Replace(routeFixture(t), `"profiles":[`, `"profiles":[`+remote+",", 1)
	before, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	change := catalogEdit{op: "renameSource", id: "local", index: 1, name: "  新来源  "}
	for _, name := range []string{" ", "\x00", "a\nb", "SENSITIVE\u202e", "\xff"} {
		bad := change
		bad.name = name
		editTestReject(t, lib, bad)
	}
	same := change
	same.name = " Local "
	if got, err := editLibrary(lib, same); err != nil || got != lib {
		t.Fatal("no-op changed library")
	}
	wrong := change
	wrong.index = 0
	editTestReject(t, lib, wrong)
	wrong.id = "remote"
	editTestReject(t, lib, wrong)
	selected := editTestApply(t, lib, catalogEdit{op: "selectSource", id: "remote"})
	editTestReject(t, selected, wrong)
	editTestReject(t, selected, change)
	dir := t.TempDir()
	keys := &windowsdesktop.MemoryKeys{}
	s, err := windowsdesktop.LoadOrCreate(dir, keys)
	if err != nil || s.Save(lib) != nil {
		t.Fatal("setup")
	}
	other, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := before.commit(s, change, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal(err)
	}
	after, err := before.commit(s, change, trayView{})
	if err != nil {
		t.Fatal(err)
	}
	if after.editorID != before.editorID || after.editor != "新来源" || after.sources[0].Name != "Local" || after.line("free").source != "新来源" || after.mappings["b"].source != "新来源" || len(filterRules(after.ruleChoices(""), "新来源", false, false)) != 3 {
		t.Fatal("wrong source labels")
	}
	change.name = "concurrent"
	if _, err := before.commit(other, change, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal("lost conflict", err)
	}
	reopened, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Text()
	if err != nil || after.checkSnapshot(got) != nil || !reflect.DeepEqual(editTestProfile(t, lib), editTestProfile(t, got)) {
		t.Fatal("runtime resources changed")
	}
	editTestPreserved(t, got)
}
