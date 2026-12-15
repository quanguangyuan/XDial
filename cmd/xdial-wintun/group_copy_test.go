package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/windowsdesktop"
)

func TestRouteGroupCopy(t *testing.T) {
	lib := strings.Replace(routeFixture(t), "\"profiles\":[", "\"groupSources\":{\"g\":{\"profileID\":\"local\"}},\"profiles\":[", 1)
	lib = editTestApply(t, lib, timingEdit("6m", keepTestURL, ""))
	lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", lineID: "g", ruleID: "one"})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	keys := &windowsdesktop.MemoryKeys{}
	store, err := windowsdesktop.LoadOrCreate(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Save(lib); err != nil {
		t.Fatal(err)
	}
	change := catalogEdit{op: "copyGroup", id: "g", name: "  " + c.groupCopyName("g") + "  "}
	if _, err = c.commit(store, change, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal(err)
	}
	if data, e := store.Text(); e != nil || data != lib {
		t.Fatal("locked save")
	}
	if _, err = c.commit(store, change, trayView{}); err != nil {
		t.Fatal(err)
	}
	if _, err = c.commit(store, change, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal(err)
	}
	fresh, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	data, err := fresh.Text()
	if err != nil {
		t.Fatal(err)
	}
	editTestPreserved(t, data)
	after, err := projectLibrary(data)
	if err != nil || len(after.groups) != 2 {
		t.Fatal("copy failed", err)
	}
	g := after.groups[1]
	l := after.line(g.id)
	if g.id == "g" || g.id == "" || l.name != "group 副本" || l.source != "" || !l.enabled || g.followed || g.referenced || g.customURL || g.interval != "6m" || g.selected != "p" || !slices.Equal(g.members, []string{"p", "q"}) || after.groupCopyName("g") != "group 副本 2" {
		t.Fatal("invalid copy")
	}
	if after.active != c.active || after.automatic != c.automatic || !slices.Equal(after.mappings["a"].bindings, c.mappings["a"].bindings) || after.line("p").refs != c.line("p").refs+1 || len(after.lines) != len(c.lines)+1 || strings.Count(data, "group_url") != 1 || strings.Count(data, "9007199254740993") != strings.Count(lib, "9007199254740993") {
		t.Fatal("unexpected field or reference")
	}
	data = editTestApply(t, data, catalogEdit{op: "chooseMember", id: g.id, lineID: "q"})
	data = editTestApply(t, data, catalogEdit{op: "memberUp", id: g.id, lineID: "q"})
	p := editTestProfile(t, data)
	original, clone := p.FindLine("g"), p.FindLine(g.id)
	if !slices.Equal(original.GroupMembers, []string{"p", "q"}) || original.GroupDefault != "" || clone.GroupDefault != "q" || !slices.Equal(clone.GroupMembers, []string{"q", "p"}) {
		t.Fatal("shared mutable state")
	}
	data = editTestApply(t, data, catalogEdit{op: "removeGroup", id: g.id})
	if got, e := projectLibrary(data); e != nil || got.line("p").refs != c.line("p").refs || !got.groups[0].referenced {
		t.Fatal("lost original")
	}
}

func TestRouteGroupCopyModes(t *testing.T) {
	lib := routeFixture(t)
	for _, id := range []string{"q", ""} {
		data := editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g", lineID: id})
		data = editTestApply(t, data, catalogEdit{op: "copyGroup", id: "g", name: "new"})
		c, err := projectLibrary(data)
		if err != nil {
			t.Fatal(err)
		}
		g := editTestProfile(t, data).FindLine(c.groups[1].id)
		if g.GroupDefault != id || (g.Type == config.LineTypeURLTest) != (id == "") || g.GroupURL != "" {
			t.Fatal("mode changed")
		}
	}
	for _, name := range []string{" gRouP ", " ", "new\nname"} {
		editTestReject(t, lib, catalogEdit{op: "copyGroup", id: "g", name: name})
	}
	for _, id := range []string{"p", "missing", ""} {
		editTestReject(t, lib, catalogEdit{op: "copyGroup", id: id, name: "Other"})
	}
	remote := strings.Replace(lib, "\"profiles\":[", "\"groupSources\":{\"g\":{\"profileID\":\"local\",\"followsMembers\":true,\"sourceMembers\":[\"p\",\"q\"]}},\"profiles\":[", 1)
	editTestReject(t, remote, catalogEdit{op: "copyGroup", id: "g", name: "Other"})
}
