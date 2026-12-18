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

func TestLineBrowserFixedAcrossGroups(t *testing.T) {
	_, lib, target, _ := groupSlotsFixture(t)
	lib = strings.Replace(lib, `"profiles":[`, `"groupSources":{"spare":{"profileID":"local","followsMembers":true,"sourceMembers":["q","p"]}},"profiles":[`, 1)
	lib = strings.Replace(lib, `"id":"auto"`, `"id":"auto","group_interval":"5m","group_url":"https://test.invalid/SENSITIVE"`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	opts := c.fixedGroupOptions(target)
	if len(opts.available) != 2 || len(opts.blocked) != 2 || opts.available[0].ordinal != 2 || opts.available[1].ordinal != 3 || !strings.Contains(opts.blocked[0].label, "已是固定出口") {
		t.Fatal(opts)
	}
	ids := []string{"spare", "auto"}
	e, pages, ok := c.fixedGroupDraft(target, ids)
	if !ok || len(pages) != 2 || !strings.Contains(pages[0], "从自动选择改为固定出口") || !strings.Contains(pages[1], "订阅成员不变") || strings.Contains(strings.Join(pages, ""), "SENSITIVE") || strings.Contains(strings.Join(pages, ""), "确认保存") {
		t.Fatal(pages)
	}
	for _, bad := range [][]string{nil, {"auto", "auto"}, {"auto", "g"}, {"parent"}} {
		if _, _, ok := c.fixedGroupDraft(target, bad); ok {
			t.Fatal(bad)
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
	if _, err = c.commit(store, e, trayView{phase: trayOnline}); err == nil {
		t.Fatal("online write")
	}
	e.groupSlots["spare"] = groupSlot{0, "q", false}
	if _, err = c.commit(store, e, trayView{}); err == nil {
		t.Fatal("wrong position")
	}
	if data, err := store.Text(); err != nil || data != lib {
		t.Fatal("partial write")
	}
	e.groupSlots["spare"] = groupSlot{1, "q", false}
	stale := editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "auto", lineID: "q"})
	editTestReject(t, stale, e)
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
	for i, g := range after.groups {
		if strings.Join(g.members, ",") != strings.Join(c.groups[i].members, ",") || g.automatic || (g.id != "parent" && g.selected != "p") {
			t.Fatal(g)
		}
	}
	if !after.groups[2].followed || !after.groups[1].customURL || after.groups[1].interval != "5m" || !strings.Contains(text, `"sourceMembers":["q","p"]`) || after.automatic != c.automatic || after.active != c.active {
		t.Fatal("lost settings")
	}
	editTestReject(t, text, e)
}

func TestGroupBrowserAutomaticGroups(t *testing.T) {
	_, lib, _, _ := groupSlotsFixture(t)
	lib = strings.Replace(lib, `"profiles":[`, `"groupSources":{"spare":{"profileID":"local","followsMembers":true,"sourceMembers":["q","p"]}},"profiles":[`, 1)
	lib = strings.Replace(lib, `"groups":[`, `"groups":[{"id":"empty","type":"selector","enabled":true,"group_members":[]},{"id":"child","type":"selector","enabled":true,"group_members":["p","direct"]},{"id":"nested","type":"selector","enabled":true,"group_members":["q","child"]},`, 1)
	lib = strings.Replace(lib, `"id":"g","name"`, `"id":"g","group_interval":"5m","name"`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	opts := c.automaticGroupOptions()
	if len(opts.available) != 4 || len(opts.blocked) != 4 || !strings.Contains(opts.blocked[2].label, "含直连") || opts.available[0].ordinal != 4 {
		t.Fatal(opts)
	}
	e, pages, ok := c.automaticGroupDraft([]string{"g", "spare", "fixed"})
	if !ok || len(pages) != 3 || !strings.Contains(pages[0], "第 2 个成员") || !strings.Contains(pages[1], "订阅成员不变") || !strings.Contains(pages[2], "5m") || strings.Contains(strings.Join(pages, ""), "SENSITIVE") {
		t.Fatal(pages)
	}
	for _, id := range []string{"empty", "auto", "child", "nested", "missing", "g"} {
		if _, _, ok := c.automaticGroupDraft([]string{"g", id}); ok {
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
	e.groupSlots["nested"] = groupSlot{0, "q", false}
	if _, err = c.commit(store, e, trayView{}); err == nil {
		t.Fatal("indirect direct accepted")
	}
	delete(e.groupSlots, "nested")
	if data, err := store.Text(); err != nil || data != lib {
		t.Fatal("partial write")
	}
	stale := editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g", lineID: "q"})
	editTestReject(t, stale, e)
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
	for i, g := range after.groups {
		_, changed := e.groupSlots[g.id]
		if strings.Join(g.members, ",") != strings.Join(c.groups[i].members, ",") || g.automatic != (changed || c.groups[i].automatic) || changed && g.selected != "" {
			t.Fatal(g)
		}
	}
	if !after.groups[5].followed || !after.groups[7].customURL || after.groups[7].interval != "5m" || after.automatic != c.automatic || after.active != c.active {
		t.Fatal("lost settings")
	}
	editTestReject(t, text, e)
}
