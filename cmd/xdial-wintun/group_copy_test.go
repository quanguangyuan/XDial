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

func TestRouteGroupCopySelection(t *testing.T) {
	lib := strings.Replace(routeFixture(t), `"lines":[`, `"lines":[{"id":"z","type":"trojan","enabled":true},`, 1)
	lib = editTestApply(t, lib, catalogEdit{op: "addMember", id: "g", lineID: "z"})
	lib = editTestApply(t, lib, timingEdit("5m", keepTestURL, ""))
	lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", lineID: "g", ruleID: "one"})
	copySelection := func(ids ...string) catalogEdit {
		return catalogEdit{op: "copyGroupSelection", id: "g", memberIDs: ids, name: "Subset"}
	}
	for _, ids := range [][]string{nil, {}, {"q", "q"}, {"q", "p"}, {"q", "missing"}, {"direct"}, {"free"}, {""}} {
		editTestReject(t, lib, copySelection(ids...))
	}
	followed := strings.Replace(lib, `"profiles":[`, `"groupSources":{"g":{"profileID":"local","followsMembers":true,"sourceMembers":["p","q","z"]}},"profiles":[`, 1)
	editTestReject(t, followed, copySelection("q"))
	for _, name := range []string{" gROUP ", " ", "bad\nname"} {
		e := copySelection("q")
		e.name = name
		editTestReject(t, lib, e)
	}
	for _, tc := range []struct{ mode, want, note string }{{"implicit", "q", "未选原固定出口"}, {"p", "q", "未选原固定出口"}, {"z", "z", "保留固定出口"}, {"", "", "保留自动选择"}} {
		src := lib
		if tc.mode != "implicit" {
			src = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g", lineID: tc.mode})
		}
		c, err := projectLibrary(src)
		if err != nil {
			t.Fatal(err)
		}
		ids := chosenMembers(c.groupSelectionOptions(c.groups[0]).available, map[string]bool{"z": true, "q": true})
		if !slices.Equal(ids, []string{"q", "z"}) || !strings.Contains(c.groupSelectionNote(c.groups[0], ids), tc.note) {
			t.Fatal(tc.mode)
		}
		text := editTestApply(t, src, copySelection(ids...))
		editTestPreserved(t, text)
		after, err := projectLibrary(text)
		if err != nil || len(after.groups) != 2 {
			t.Fatal(err)
		}
		g := after.groups[1]
		if g.id == "g" || g.selected != tc.want || g.automatic != (tc.mode == "") || !slices.Equal(g.members, ids) || g.followed || g.referenced || g.customURL || g.interval != "5m" || after.active != c.active || !slices.Equal(after.mappings["a"].bindings, c.mappings["a"].bindings) || !slices.Equal(after.groups[0].members, c.groups[0].members) || after.groups[0].selected != c.groups[0].selected || after.line("p").refs != c.line("p").refs || after.line("z").refs != c.line("z").refs+1 || strings.Count(text, "group_url") != 1 || strings.Count(text, "9007199254740993") != strings.Count(lib, "9007199254740993") {
			t.Fatal("invalid subset", tc.mode)
		}
	}
}

func TestLineBrowserGroupFromLines(t *testing.T) {
	lib := routeFixture(t)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	opts := c.memberChoices(groupRow{})
	ids := chosenMembers(opts.available, map[string]bool{"q": true, "p": true, "g": true, "off": true, "free": true, "other": true})
	if !slices.Equal(ids, []string{"p", "q", "g"}) {
		t.Fatal(ids)
	}
	create := func(name, outlet string, ids ...string) catalogEdit {
		return catalogEdit{op: "groupFromLines", name: name, memberIDs: ids, lineID: outlet}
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
	for _, bad := range []catalogEdit{create("New", "p"), create("New", "q", "p"), create("New", "p", "q", "p"), create("New", "p", "p", "p"), create("New", "free", "free"), create("New", "missing", "missing"), create(" group ", "p", "p"), create(" ", "p", "p")} {
		if _, err = c.commit(store, bad, trayView{}); err == nil {
			t.Fatal("invalid group")
		}
	}
	draft := create(" New ", "q", ids...)
	if _, err = c.commit(store, draft, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal(err)
	}
	if text, err := store.Text(); err != nil || text != lib {
		t.Fatal("partial group")
	}
	if _, err = c.commit(store, draft, trayView{}); err != nil {
		t.Fatal(err)
	}
	if _, err = c.commit(store, draft, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal("stale group")
	}
	fresh, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	out, err := fresh.Text()
	if err != nil {
		t.Fatal(err)
	}
	editTestPreserved(t, out)
	after, err := projectLibrary(out)
	if err != nil || len(after.groups) != 2 {
		t.Fatal(err)
	}
	g := after.groups[1]
	line := after.line(g.id)
	if line.name != "New" || !line.enabled || line.source != "" || !slices.Equal(g.members, ids) || g.selected != "q" || g.automatic || g.customURL || g.referenced || after.active != c.active || after.automatic != c.automatic || after.line("g").refs != c.line("g").refs+1 || strings.Count(out, "group_url") != 1 {
		t.Fatal("bad group")
	}
}

func TestLineBrowserGroupAutomatic(t *testing.T) {
	lib := routeFixture(t)
	create := func(ids ...string) catalogEdit {
		return catalogEdit{op: "groupFromLines", name: "Automatic", automaticGroup: true, memberIDs: ids}
	}
	editTestReject(t, lib, create())
	invalid := create("q")
	invalid.lineID = "q"
	editTestReject(t, lib, invalid)
	out := editTestApply(t, lib, create("p", "g"))
	editTestPreserved(t, out)
	after, err := projectLibrary(out)
	if err != nil || len(after.groups) != 2 {
		t.Fatal(err)
	}
	auto := after.groups[1]
	if !auto.automatic || auto.selected != "" || auto.customURL || auto.interval != "" || !slices.Equal(auto.members, []string{"p", "g"}) || after.active != "a" || after.groups[0].selected != "p" || strings.Count(out, "group_url") != 1 {
		t.Fatal("invalid automatic group")
	}
	editTestReject(t, out, catalogEdit{op: "addMember", id: "g", lineID: "direct"})
	lib = editTestApply(t, lib, catalogEdit{op: "addMember", id: "g", lineID: "direct"})
	lib = editTestApply(t, lib, catalogEdit{op: "groupFromLines", name: "Nested", lineID: "p", memberIDs: []string{"p", "g"}})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	parent := c.groups[1].id
	opts := c.memberChoices(groupRow{})
	restricted := map[string]bool{"direct": true, "g": true, parent: true}
	for _, r := range opts.available {
		if opts.fixedOnly[r.id] != restricted[r.id] || strings.Contains(r.label, "仅限固定组") != restricted[r.id] {
			t.Fatal(r.id)
		}
	}
	for id := range restricted {
		editTestReject(t, lib, create(id))
		fixed := create(id)
		fixed.automaticGroup = false
		fixed.lineID = id
		editTestApply(t, lib, fixed)
	}
}

func TestLineBrowserGroupScene(t *testing.T) {
	lib := editTestApply(t, interleavedFixture(t), catalogEdit{op: "defaultOutlet", id: "b", lineID: "free", previousLineID: "direct"})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	e := catalogEdit{op: "groupFromLines", targetSceneID: "b", previousLineID: "free", memberIDs: []string{"p", "q"}, lineID: "q", name: "New"}
	preview := catalogEdit{op: "newGroupOutlet", id: "b", previousLineID: "free"}
	if body, ok := c.vpnPreview(preview); !ok || !strings.Contains(body, "保存后无可拨 VPN") || !strings.Contains(body, "Free") || strings.Contains(body, ".invalid") {
		t.Fatal("fallback preview")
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
	bad := e
	bad.previousLineID = "direct"
	if _, err = c.commit(store, bad, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal(err)
	}
	bad = e
	bad.targetSceneID = "unknown"
	if _, err = c.commit(store, bad, trayView{}); err == nil {
		t.Fatal("missing target")
	}
	if text, err := store.Text(); err != nil || text != lib {
		t.Fatal("partial group saved")
	}
	if _, err = c.commit(store, e, trayView{}); err != nil {
		t.Fatal(err)
	}
	fresh, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	out, err := fresh.Text()
	if err != nil {
		t.Fatal(err)
	}
	editTestPreserved(t, out)
	after, err := projectLibrary(out)
	if err != nil || len(after.groups) != 2 {
		t.Fatal(err)
	}
	g := after.groups[1]
	if !g.referenced || g.selected != "q" || after.scene("b").defaultID != g.id || after.scene("b").vpnID != "" || after.scene("a").defaultID != c.scene("a").defaultID || after.active != c.active || after.automatic != c.automatic || !after.mappings["b"].interleaved || !slices.Equal(after.mappings["b"].bindings, c.mappings["b"].bindings) {
		t.Fatal("unexpected scene change")
	}
	e.automaticGroup = true
	e.lineID = ""
	auto, err := projectLibrary(editTestApply(t, lib, e))
	if err != nil || !auto.groups[1].automatic || auto.scene("b").defaultID != auto.groups[1].id {
		t.Fatal("auto group")
	}
	remote := strings.Replace(lib, `"name":"Local"`, `"name":"Local","source":{}`, 1)
	editTestReject(t, remote, e)
	c.scenes[0].subscriptionDefault = true
	if rows := c.localGroupTargets(); len(rows) != 1 || rows[0].ordinal != 2 || rows[0].id != "b" {
		t.Fatal("subscription default")
	}
	c.mappings["b"] = mappingRow{remote: true}
	if len(c.localGroupTargets()) != 0 {
		t.Fatal("remote")
	}
}
