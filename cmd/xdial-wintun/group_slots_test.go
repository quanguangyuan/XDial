package main

import (
	"github.com/kafeifei/xdial/core/windowsdesktop"
	"strings"
	"testing"
)

func groupSlotsFixture(t *testing.T) (catalog, string, memberChoice, memberChoice) {
	t.Helper()
	lib := strings.Replace(routeFixture(t), `"lines":[`, `"lines":[{"id":"z","type":"trojan","enabled":true},`, 1)
	lib = strings.Replace(lib, `"groups":[`, `"groups":[
 {"id":"fixed","type":"selector","name":"group","enabled":true,"group_members":["q","p"],"group_default":"p"},
 {"id":"auto","type":"urltest","enabled":true,"group_members":["p","q"]},
 {"id":"spare","type":"selector","enabled":true,"group_members":["q","p"]},
 {"id":"parent","type":"selector","enabled":true,"group_members":["g"]},`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	var old, target memberChoice
	for _, l := range c.lineChoices() {
		switch l.id {
		case "p":
			old = l
		case "z":
			target = l
		}
	}
	return c, lib, old, target
}

func TestLineBrowserGroupSlots(t *testing.T) {
	c, lib, old, target := groupSlotsFixture(t)
	ids := []string{"g", "auto", "fixed", "spare"}
	e, pages, ok := c.groupSlotDraft(old, target, ids)
	if !ok || len(pages) != 4 || !strings.Contains(pages[0], "固定出口将同步") || !strings.Contains(pages[1], "保留自动选择") || !strings.Contains(pages[2], "固定出口不变") || !strings.Contains(pages[3], "F5 第 5 组") || strings.Contains(strings.Join(pages, ""), "SENSITIVE") {
		t.Fatal(pages)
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
	if _, err = c.commit(store, e, trayView{phase: trayOnline}); err == nil {
		t.Fatal("online write")
	}
	if _, err = c.commit(store, e, trayView{}); err != nil {
		t.Fatal(err)
	}
	if _, err = c.commit(store, e, trayView{}); err == nil {
		t.Fatal("stale write")
	}
	fresh, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	text, err := fresh.Text()
	if err != nil {
		t.Fatal(err)
	}
	editTestPreserved(t, text)
	after, err := projectLibrary(text)
	if err != nil {
		t.Fatal(err)
	}
	for i, g := range after.groups {
		if strings.Join(g.members, ",") != []string{"q,z", "z,q", "q,z", "g", "z,q"}[i] || g.selected != []string{"z", "", "q", "g", "z"}[i] || g.automatic != c.groups[i].automatic {
			t.Fatal(g)
		}
	}
	if after.line("p").id == "" || after.line("z").refs != 4 || !strings.Contains(text, `"more":9007199254740993`) {
		t.Fatal("lost line or metadata")
	}
	followed := strings.Replace(lib, `"profiles":[`, `"groupSources":{"g":{"profileID":"local","followsMembers":true,"sourceMembers":["p","q"]}},"profiles":[`, 1)
	editTestReject(t, followed, e)
	changed := editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g", lineID: "q"})
	editTestReject(t, changed, e)
	for _, id := range []string{"q", "parent", "direct", "free", "off", "p"} {
		bad := e
		bad.lineID = id
		editTestReject(t, lib, bad)
		for _, l := range c.lineChoices() {
			if l.id == id {
				if _, _, ok := c.groupSlotDraft(old, l, ids); ok {
					t.Fatal(id)
				}
			}
		}
	}
	for _, bad := range [][]string{nil, {"g", "g"}, {"g", "parent"}} {
		if _, _, ok := c.groupSlotDraft(old, target, bad); ok {
			t.Fatal(bad)
		}
	}
}

func TestLineBrowserRemoveAcrossGroups(t *testing.T) {
	_, lib, old, _ := groupSlotsFixture(t)
	lib = strings.Replace(lib, `"groups":[`, `"groups":[{"id":"single","type":"selector","enabled":true,"group_members":["p"]},{"id":"used","type":"selector","enabled":true,"group_members":["p"]},`, 1)
	lib = strings.Replace(lib, `"default_line_id":"direct"`, `"default_line_id":"used"`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range c.lineChoices() {
		if l.id == "p" {
			old = l
		}
	}
	opts := c.groupRemovalOptions(old)
	if len(opts.available) != 3 || len(opts.blocked) != 3 || !strings.Contains(opts.blocked[0].label, "至少保留") || !strings.Contains(opts.blocked[1].label, "固定出口") {
		t.Fatal(opts)
	}
	e, pages, ok := c.groupRemovalDraft(old, []string{"spare", "single", "auto"})
	if !ok || len(pages) != 3 || !strings.Contains(pages[0], "保留 0 项") || !strings.Contains(pages[1], "保留自动选择") || !strings.Contains(pages[2], "固定出口不变") {
		t.Fatal(pages)
	}
	for _, id := range []string{"used", "fixed", "g", "missing", "auto"} {
		if _, _, ok := c.groupRemovalDraft(old, []string{"auto", id}); ok {
			t.Fatal(id)
		}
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
	for _, id := range []string{"used", "fixed", "g"} {
		for _, g := range c.groups {
			if g.id == id {
				pos := 0
				if id == "fixed" {
					pos = 1
				}
				e.groupSlots[id] = groupSlot{pos, g.selected, g.automatic}
			}
		}
		if _, err = c.commit(store, e, trayView{}); err == nil {
			t.Fatal("unsafe removal", id)
		}
		delete(e.groupSlots, id)
		if data, err := store.Text(); err != nil || data != lib {
			t.Fatal("partial save")
		}
	}
	changed := editTestApply(t, lib, catalogEdit{op: "memberDown", id: "auto", lineID: "p"})
	editTestReject(t, changed, e)
	followed := strings.Replace(lib, `"profiles":[`, `"groupSources":{"spare":{"profileID":"local","followsMembers":true,"sourceMembers":["q","p"]}},"profiles":[`, 1)
	editTestReject(t, followed, e)
	if _, err = c.commit(store, e, trayView{}); err != nil {
		t.Fatal(err)
	}
	fresh, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	text, err := fresh.Text()
	if err != nil {
		t.Fatal(err)
	}
	editTestPreserved(t, text)
	after, err := projectLibrary(text)
	if err != nil {
		t.Fatal(err)
	}
	if after.line("p").id == "" || after.line("p").refs != c.line("p").refs-3 || after.active != c.active || after.scene("a").defaultID != "used" {
		t.Fatal("references changed")
	}
	for i, g := range after.groups {
		if strings.Join(g.members, ",") != []string{"", "p", "q,p", "q", "q", "g", "p,q"}[i] || g.automatic != c.groups[i].automatic {
			t.Fatal(g)
		}
	}
}
