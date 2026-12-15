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
