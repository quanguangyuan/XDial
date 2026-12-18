package main

import (
	"errors"
	"github.com/kafeifei/xdial/core/windowsdesktop"
	"strings"
	"testing"
)

func TestCatalogResourceDestination(t *testing.T) {
	lib := strings.Replace(editFixture, `"profiles":[`, `"profiles":[`+editRemote+",", 1)
	lib = editTestApply(t, lib, catalogEdit{op: "createSource", id: "local", index: 2, name: "Local"})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	field, rows := c.localSourceField()
	if field.Selected != 1 || len(rows) != 2 || field.Choices[1] != "第 3 项 · Local" || rows[0].ordinal != 2 {
		t.Fatal(field)
	}
	lib = editTestApply(t, lib, catalogEdit{op: "selectSource", id: "remote"})
	before, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	if f, _ := before.localSourceField(); f.Selected != 0 || f.Choices[0] != "第 2 项 · Local" {
		t.Fatal(f)
	}
	for _, change := range []catalogEdit{{op: "vpn", name: "Test", server: "new.invalid", enabled: true}, {op: "manualRule", name: "Test", domains: "new.invalid", enabled: true}} {
		change.index = 2
		change.targetSourceID = rows[1].id
		bad := change
		bad.index = 1
		editTestReject(t, lib, bad)
		bad.index = 0
		bad.targetSourceID = "remote"
		editTestReject(t, lib, bad)
		bad = change
		bad.id = "free"
		editTestReject(t, lib, bad)
		dir := t.TempDir()
		keys := &windowsdesktop.MemoryKeys{}
		s, err := windowsdesktop.LoadOrCreate(dir, keys)
		if err != nil || s.Save(lib) != nil {
			t.Fatal("setup")
		}
		bad = change
		bad.domains = ""
		bad.server = ""
		if _, err = before.commit(s, bad, trayView{}); err == nil {
			t.Fatal("invalid draft saved")
		}
		if text, err := s.Text(); err != nil || text != lib {
			t.Fatal("early source switch")
		}
		after, err := before.commit(s, change, trayView{})
		if err != nil {
			t.Fatal(change.op, err)
		}
		if after.editorID != rows[1].id || after.active != before.active || after.automatic != before.automatic || len(after.sourceResources(after.editorID, change.op == "manualRule")) != 1 || after.sources[0] != before.sources[0] || after.sources[1] != before.sources[1] {
			t.Fatal("wrong resource owner")
		}
		if _, err = before.commit(s, change, trayView{}); !errors.Is(err, errChanged) {
			t.Fatal("stale edit")
		}
		reopened, err := windowsdesktop.Load(dir, keys)
		if err != nil {
			t.Fatal(err)
		}
		got, err := reopened.Text()
		if err != nil || after.checkSnapshot(got) != nil {
			t.Fatal("reopen")
		}
		editTestPreserved(t, got)
	}
}
