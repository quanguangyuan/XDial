package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/windowsdesktop"
)

func routeFixture(t *testing.T) string {
	t.Helper()
	lib := strings.Replace(editFixture, `"lines":[`, `"lines":[{"id":"p","type":"trojan","enabled":true},{"id":"q","type":"vmess","enabled":true},`, 1)
	lib = strings.Replace(lib, `"rule_sets":[`, `"rule_sets":[{"id":"one","enabled":true,"type":"manual"},{"id":"two","enabled":true,"type":"url","url":"https://test.invalid/SENSITIVE"},`, 1)
	lib = strings.Replace(lib, `"scenarios":[`, `"groups":[{"id":"g","name":"group","type":"selector","enabled":true,"group_members":["p","q"],"group_url":"https://test.invalid/SENSITIVE","more":9007199254740993}],"scenarios":[`, 1)
	editTestProfile(t, lib)
	return lib
}
func TestRouteGroupSelection(t *testing.T) {
	lib := routeFixture(t)
	for _, id := range []string{"free", "off", "other", "p", "g", "missing"} {
		editTestReject(t, lib, catalogEdit{op: "addMember", id: "g", lineID: id})
	}
	editTestReject(t, lib, catalogEdit{op: "removeMember", id: "g", lineID: "p"})
	lib = editTestApply(t, lib, catalogEdit{op: "memberUp", id: "g", lineID: "q"})
	g := editTestProfile(t, lib).FindLine("g")
	if g.GroupDefault != "p" || !slices.Equal(g.GroupMembers, []string{"q", "p"}) {
		t.Fatal("implicit selection changed")
	}
	lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g"})
	if editTestProfile(t, lib).FindLine("g").Type != config.LineTypeURLTest {
		t.Fatal("automatic not saved")
	}
	editTestReject(t, lib, catalogEdit{op: "addMember", id: "g", lineID: "direct"})
	lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g", lineID: "q"})
	lib = editTestApply(t, lib, catalogEdit{op: "removeMember", id: "g", lineID: "p"})
	lib = editTestApply(t, lib, catalogEdit{op: "group", name: "Next"})
	c, e := projectLibrary(lib)
	if e != nil || len(c.groups) != 2 || c.groups[0].selected != "q" || strings.Contains(fmt.Sprint(c), "SENSITIVE") {
		t.Fatal("projection")
	}
	id := c.groups[1].id
	for _, e := range []catalogEdit{{op: "scene", name: "Empty", lineID: id}, {op: "addBinding", id: "a", ruleID: "one", lineID: id}, {op: "addMember", id: "g", lineID: id}, {op: "chooseMember", id: id}} {
		editTestReject(t, lib, e)
	}
	lib = editTestApply(t, lib, catalogEdit{op: "group", id: id, name: "Nested"})
	lib = editTestApply(t, lib, catalogEdit{op: "addMember", id: id, lineID: "g"})
	editTestReject(t, lib, catalogEdit{op: "addMember", id: "g", lineID: id})
	editTestReject(t, lib, catalogEdit{op: "removeGroup", id: "g"})
	editTestReject(t, lib, catalogEdit{op: "removeMember", id: "g", lineID: "q"})
	lib = editTestApply(t, lib, catalogEdit{op: "addMember", id: "g", lineID: "direct"})
	editTestReject(t, lib, catalogEdit{op: "chooseMember", id: id})
	lib = editTestApply(t, lib, catalogEdit{op: "removeGroup", id: id})
	if !strings.Contains(lib, `"more":9007199254740993`) || !strings.Contains(lib, `"group_url":"https://test.invalid/SENSITIVE"`) {
		t.Fatal("lost group fields")
	}
	editTestPreserved(t, lib)
}
func TestRouteSubscriptionOwnership(t *testing.T) {
	lib := strings.Replace(routeFixture(t), `"profiles":[`, `"groupSources":{"g":{"profileID":"local","followsMembers":true,"sourceMembers":["p","q"]}},"profiles":[`, 1)
	lib = strings.Replace(lib, `"name":"Local"`, `"name":"Local","source":{}`, 1)
	for _, e := range []catalogEdit{{op: "memberDown", id: "g", lineID: "p"}, {op: "addMember", id: "g", lineID: "direct"}, {op: "removeGroup", id: "g"}, {op: "group", id: "g", name: "changed"}, {op: "setBinding", id: "b", ruleID: "r", lineID: "direct"}, {op: "addBinding", id: "a", ruleID: "one", lineID: "g"}} {
		editTestReject(t, lib, e)
	}
	lib = editTestApply(t, lib, timingEdit("6m", replaceTestURL, "https://probe.invalid/sub"))
	if g := editTestProfile(t, lib).FindLine("g"); g.GroupURL != "https://probe.invalid/sub" || g.GroupInterval != "6m" {
		t.Fatal("subscription override")
	}
	editTestReject(t, lib, catalogEdit{op: "removeMember", id: "g", lineID: "q"})
	lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g", lineID: "q"})
	c, err := projectLibrary(lib)
	if err != nil || !c.groups[0].followed || c.groups[0].selected != "q" || !c.mappings["b"].remote || !strings.Contains(lib, `"sourceMembers":["p","q"]`) {
		t.Fatal("subscription metadata")
	}
}
func TestRouteMappingCommit(t *testing.T) {
	dir := t.TempDir()
	keys := &windowsdesktop.MemoryKeys{}
	store, err := windowsdesktop.LoadOrCreate(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	lib := routeFixture(t)
	if err = store.Save(lib); err != nil {
		t.Fatal(err)
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	first := catalogEdit{op: "addBinding", id: "a", ruleID: "one", lineID: "g"}
	if _, err = c.commit(store, first, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal("online mutation")
	}
	before := c
	for _, e := range []catalogEdit{first, {op: "addBinding", id: "a", ruleID: "two", lineID: "free"}, {op: "bindingUp", id: "a", index: 1, ruleID: "two"}} {
		c, err = c.commit(store, e, trayView{})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err = before.commit(store, first, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal("stale mutation")
	}
	fresh, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	next, err := fresh.Text()
	if err != nil {
		t.Fatal(err)
	}
	got, err := projectLibrary(next)
	if err != nil || got.active != "a" || got.selected().id != "free" || got.mappings["a"].bindings[0].rule != "two" || !got.groups[0].referenced {
		t.Fatal("reopen")
	}
	for _, e := range []catalogEdit{first, {op: "removeGroup", id: "g"}, {op: "addBinding", id: "a", ruleID: "r", lineID: "free"}, {op: "setBinding", id: "a", ruleID: "two", lineID: "off"}, {op: "removeBinding", id: "a", ruleID: "one"}, {op: "bindingDown", id: "a", index: 1, ruleID: "one"}} {
		editTestReject(t, next, e)
	}
	next = editTestApply(t, next, catalogEdit{op: "removeBinding", id: "a", ruleID: "two"})
	if editTestProfile(t, next).ActiveVPNLine() != nil {
		t.Fatal("stale VPN")
	}
	editTestPreserved(t, next)
}
func interleavedFixture(t *testing.T) string {
	t.Helper()
	lib := strings.Replace(routeFixture(t), `"id":"r","type":"manual","enabled":false`, `"id":"r","type":"group","enabled":true,"conditions":[{"id":"first","type":"manual"},{"id":"last","type":"manual"}]`, 1)
	lib = strings.Replace(lib, `"bindings":[`, `"match_order":["last","one","first"],"bindings":[{"rule_set_id":"one","line_id":"direct"},`, 1)
	lib = strings.Replace(lib, `"futureBinding":true`, `"condition_ids":["first","last"],"futureBinding":true`, 1)
	return lib
}

func TestRouteMappingInterleaved(t *testing.T) {
	lib := interleavedFixture(t)
	for _, op := range []string{"removeBinding", "bindingUp", "addBinding"} {
		editTestReject(t, lib, catalogEdit{op: op, id: "b", index: 1, ruleID: "r", lineID: "g"})
	}
	next := editTestApply(t, lib, catalogEdit{op: "setBinding", id: "b", index: 1, ruleID: "r", lineID: "g"})
	editTestPreserved(t, next)
	p := editTestProfile(t, next)
	if !slices.Equal(p.Scenarios[1].Bindings[1].ConditionIDs, []string{"first", "last"}) {
		t.Fatal("condition selection lost")
	}
	expanded, err := config.ExpandRuleSetGroups(p)
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"last", "one", "first"} {
		b := expanded.Scenarios[1].Bindings[i]
		if b.RuleSetID != id || (b.LineID == "g") != (i != 1) {
			t.Fatal("interleaved mapping changed")
		}
	}
}

func TestRouteMemberSearch(t *testing.T) {
	c := catalog{lines: []lineRow{
		{id: "a", name: "同名", kind: config.LineTypeTrojan, source: "East", enabled: true, server: "hidden.invalid"},
		{id: "b", name: "同名", kind: config.LineTypeTrojan, source: "West", enabled: true},
		{id: "g", kind: config.LineTypeSelector, enabled: true},
		{id: "existing", kind: config.LineTypeTrojan, enabled: true},
		{id: "off", kind: config.LineTypeTrojan},
		{id: "draft", kind: config.LineTypeSelector, emptyGroup: true, enabled: true},
		{id: "vpn", kind: config.LineTypeVPN, enabled: true},
		{id: "direct", kind: config.LineTypeDirect, enabled: true},
	}}
	g := groupRow{id: "g", members: []string{"existing"}}
	all := c.memberChoices(g).available
	if len(all) != 3 || len(filterMembers(all, "hidden.invalid", nil, false)) != 0 {
		t.Fatal("candidate bounds")
	}
	chosen := map[string]bool{}
	for i, q := range []string{"west 同名 TROJAN", "  EAST  "} {
		rows := filterMembers(all, q, chosen, false)
		if len(rows) != 1 || rows[0].ordinal != 2-i {
			t.Fatal("search")
		}
		chosen[rows[0].id] = true
	}
	if !slices.Equal(chosenMembers(all, chosen), []string{"a", "b"}) || len(filterMembers(all, "", chosen, true)) != 2 {
		t.Fatal("selection order")
	}
	g.automatic = true
	if len(c.memberChoices(g).available) != 2 {
		t.Fatal("direct offered to automatic group")
	}
	g.followed = true
	if len(c.memberChoices(g).available) != 0 {
		t.Fatal("subscription editable")
	}
}

func TestRouteBatchCommit(t *testing.T) {
	lib := routeFixture(t)
	lib = editTestApply(t, lib, catalogEdit{op: "group", name: "Target"})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	id := c.groups[1].id
	change := func(ids ...string) catalogEdit { return catalogEdit{op: "addMembers", id: id, memberIDs: ids} }
	for _, e := range []catalogEdit{change(), change("p", "p"), change("p", "off"), change("q", "free"), change("p", "missing"), change("q", id)} {
		editTestReject(t, lib, e)
	}
	keys := &windowsdesktop.MemoryKeys{}
	dir := t.TempDir()
	store, err := windowsdesktop.LoadOrCreate(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Save(lib); err != nil {
		t.Fatal(err)
	}
	batch := change("q", "g")
	if _, err = c.commit(store, batch, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal("online edit")
	}
	if _, err = c.commit(store, change("p", "p"), trayView{}); err == nil {
		t.Fatal("duplicate saved")
	}
	if data, e := store.Text(); e != nil || data != lib {
		t.Fatal("partial save")
	}
	next, err := c.commit(store, batch, trayView{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.commit(store, change("p"), trayView{}); !errors.Is(err, errChanged) {
		t.Fatal("stale edit")
	}
	reopened, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	data, err := reopened.Text()
	if err != nil {
		t.Fatal(err)
	}
	if next.groups[1].selected != "q" || !slices.Equal(editTestProfile(t, data).FindLine(id).GroupMembers, batch.memberIDs) {
		t.Fatal("order or implicit selection changed")
	}
	editTestReject(t, data, catalogEdit{op: "addMembers", id: "g", memberIDs: []string{"direct", id}})
	editTestReject(t, data, change("p", "q"))
	data = editTestApply(t, data, catalogEdit{op: "chooseMember", id: id})
	editTestReject(t, data, change("p", "direct"))
	editTestPreserved(t, data)
}

func TestRouteMemberPreflight(t *testing.T) {
	lib := strings.Replace(routeFixture(t), `"groups":[`, `"groups":[
 {"id":"top","name":"same","enabled":true,"type":"urltest","group_members":["mid"]},
 {"id":"mid","name":"same","enabled":true,"type":"selector","group_members":["g"]},
 {"id":"nested","name":"same","enabled":true,"type":"selector","group_members":["p","leaf"]},
 {"id":"leaf","name":"same","enabled":true,"type":"selector","group_members":["q","direct"]},
 {"id":"safe","name":"same","enabled":true,"type":"selector","group_members":["p"]},`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	var target groupRow
	for _, g := range c.groups {
		opts := c.memberChoices(g)
		if opts.containsDirect != (g.id == "nested" || g.id == "leaf") {
			t.Fatal(g.id, "direct reachability")
		}
		if g.id == "g" {
			target = g
		}
		if g.id == "nested" {
			editTestReject(t, lib, catalogEdit{op: "chooseMember", id: g.id})
		}
	}
	opts := c.memberChoices(target)
	if len(opts.available) != 1 || opts.available[0].id != "safe" {
		t.Fatal(opts)
	}
	for id, reason := range map[string]string{"top": "循环", "mid": "循环", "nested": "直连", "leaf": "直连", "direct": "直连", "free": "直接绑定", "off": "停用"} {
		if !slices.ContainsFunc(opts.blocked, func(v memberChoice) bool { return v.id == id && strings.Contains(v.label, reason) }) {
			t.Fatal(id, opts.blocked)
		}
		editTestReject(t, lib, catalogEdit{op: "addMembers", id: "g", memberIDs: []string{"safe", id}})
	}
	lib = editTestApply(t, lib, catalogEdit{op: "addMembers", id: "g", memberIDs: []string{"safe"}})
	if !slices.Equal(editTestProfile(t, lib).FindLine("g").GroupMembers, []string{"p", "q", "safe"}) {
		t.Fatal("batch order")
	}
	lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "top", lineID: "mid"})
	c, err = projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	opts = c.memberChoices(c.groups[len(c.groups)-1])
	if !slices.ContainsFunc(opts.available, func(v memberChoice) bool { return v.id == "nested" }) {
		t.Fatal("restriction persisted after changing ancestor to fixed")
	}
}

func TestRouteBatchRemove(t *testing.T) {
	lib := routeFixture(t)
	lib = strings.Replace(lib, "\"lines\":[", "\"lines\":[{\"id\":\"z\",\"type\":\"trojan\",\"enabled\":true},", 1)
	lib = editTestApply(t, lib, catalogEdit{op: "addMembers", id: "g", memberIDs: []string{"z", "direct"}})
	remove := func(ids ...string) catalogEdit { return catalogEdit{op: "removeMembers", id: "g", memberIDs: ids} }
	editTestReject(t, lib, remove("p", "z"))
	lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g", lineID: "q"})
	dir := t.TempDir()
	keys := &windowsdesktop.MemoryKeys{}
	store, err := windowsdesktop.LoadOrCreate(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Save(lib); err != nil {
		t.Fatal(err)
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []catalogEdit{remove(), remove("z", "q"), remove("z", "z"), remove("z", "missing"), remove("p", "z", "q", "direct")} {
		if _, err = c.commit(store, e, trayView{}); err == nil {
			t.Fatal("invalid removal accepted")
		}
	}
	batch := remove("z", "p")
	if _, err = c.commit(store, batch, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal(err)
	}
	if data, e := store.Text(); e != nil || data != lib {
		t.Fatal("partial removal")
	}
	if _, err = c.commit(store, batch, trayView{}); err != nil {
		t.Fatal(err)
	}
	if _, err = c.commit(store, batch, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal("stale batch")
	}
	fresh, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	data, err := fresh.Text()
	if err != nil {
		t.Fatal(err)
	}
	p := editTestProfile(t, data)
	g := p.FindLine("g")
	if !slices.Equal(g.GroupMembers, []string{"q", "direct"}) || g.GroupDefault != "q" || p.FindLine("z") == nil || p.FindLine("p") == nil || !strings.Contains(data, "9007199254740993") || !strings.Contains(data, "test.invalid/SENSITIVE") {
		t.Fatal("lost order, selection, lines or metadata")
	}
}

func TestRouteBatchRemoveProtection(t *testing.T) {
	lib := routeFixture(t)
	batch := catalogEdit{op: "removeMembers", id: "g", memberIDs: []string{"q", "p"}}
	sub := strings.Replace(lib, "\"profiles\":[", "\"groupSources\":{\"g\":{\"profileID\":\"local\",\"followsMembers\":true,\"sourceMembers\":[\"p\",\"q\"]}},\"profiles\":[", 1)
	editTestReject(t, sub, catalogEdit{op: "removeMembers", id: "g", memberIDs: []string{"q"}})
	lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g"})
	referenced := editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", ruleID: "one", lineID: "g"})
	editTestReject(t, referenced, batch)
	kept := editTestApply(t, referenced, catalogEdit{op: "removeMembers", id: "g", memberIDs: []string{"p"}})
	if editTestProfile(t, kept).FindLine("g").Type != config.LineTypeURLTest {
		t.Fatal("lost automatic mode")
	}
	draft := editTestApply(t, lib, batch)
	g := editTestProfile(t, draft).FindLine("g")
	if len(g.GroupMembers) != 0 || g.GroupDefault != "" || g.Type != config.LineTypeSelector {
		t.Fatal("expected empty draft")
	}
}

func TestRouteBatchMapping(t *testing.T) {
	lib := interleavedFixture(t)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	keys := &windowsdesktop.MemoryKeys{}
	dir := t.TempDir()
	store, err := windowsdesktop.LoadOrCreate(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Save(lib); err != nil {
		t.Fatal(err)
	}
	first := bindingTarget{0, "one", "direct"}
	second := bindingTarget{1, "r", "other"}
	batch := func(targets ...bindingTarget) catalogEdit {
		return catalogEdit{op: "setBindings", id: "b", lineID: "g", bindingTargets: targets}
	}
	change := batch(second, first)
	disabled := change
	disabled.lineID = "off"
	for _, e := range []catalogEdit{batch(), disabled, batch(first, first), batch(second, bindingTarget{-1, "one", "direct"}), batch(first, bindingTarget{1, "wrong", "other"}), batch(first, bindingTarget{1, "r", "direct"})} {
		if _, err = c.commit(store, e, trayView{}); err == nil {
			t.Fatal("invalid batch")
		}
	}
	if _, err = c.commit(store, change, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal("online batch")
	}
	if data, err := store.Text(); err != nil || data != lib {
		t.Fatal("partial write")
	}
	if _, err = c.commit(store, change, trayView{}); err != nil {
		t.Fatal(err)
	}
	if _, err = c.commit(store, change, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal("stale batch")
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
	p := editTestProfile(t, data)
	sc := p.Scenarios[1]
	if p.ActiveScenarioID != "a" || sc.DefaultLineID != "direct" || !slices.Equal(sc.Bindings[1].ConditionIDs, []string{"first", "last"}) || !strings.Contains(data, "futureBinding") {
		t.Fatal("scene metadata changed")
	}
	expanded, err := config.ExpandRuleSetGroups(p)
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"last", "one", "first"} {
		b := expanded.Scenarios[1].Bindings[i]
		if b.RuleSetID != id || b.LineID != "g" {
			t.Fatal("order or destination changed")
		}
	}
	remote := strings.Replace(lib, "\"name\":\"Local\"", "\"name\":\"Local\",\"source\":{}", 1)
	editTestReject(t, remote, change)
	partial := editTestProfile(t, editTestApply(t, lib, batch(first)))
	if partial.Scenarios[1].Bindings[1].LineID != "other" {
		t.Fatal("unselected row changed")
	}
}

func TestRouteBatchRemoveMappings(t *testing.T) {
	lib := strings.Replace(routeFixture(t), "\"rule_sets\":[", "\"rule_sets\":[{\"id\":\"three\",\"type\":\"manual\",\"enabled\":true},", 1)
	for _, b := range []struct{ scene, rule, line string }{{"a", "one", "g"}, {"b", "one", "free"}, {"b", "two", "g"}, {"b", "three", "p"}} {
		lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: b.scene, ruleID: b.rule, lineID: b.line})
	}
	before, err := projectLibrary(lib)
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
	remove := func(rows ...bindingTarget) catalogEdit {
		return catalogEdit{op: "removeBindings", id: "b", bindingTargets: rows}
	}
	one := bindingTarget{1, "one", "free"}
	three := bindingTarget{3, "three", "p"}
	change := remove(three, one)
	for _, bad := range []catalogEdit{remove(), remove(one, one), remove(three, bindingTarget{1, "one", "g"}), remove(one, bindingTarget{3, "two", "p"}), remove(three, bindingTarget{4, "one", "free"})} {
		if _, err = before.commit(store, bad, trayView{}); err == nil {
			t.Fatal("invalid removal accepted")
		}
	}
	if _, err = before.commit(store, change, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal(err)
	}
	if data, e := store.Text(); e != nil || data != lib {
		t.Fatal("partial removal")
	}
	if _, err = before.commit(store, change, trayView{}); err != nil {
		t.Fatal(err)
	}
	if _, err = before.commit(store, change, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal("stale removal")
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
	if err != nil || !slices.Equal(after.mappings["a"].bindings, before.mappings["a"].bindings) || !slices.Equal(after.mappings["b"].bindings, []bindingRow{{"r", "other", 0}, {"two", "g", 0}}) {
		t.Fatal("wrong rows or order", err)
	}
	refs := map[string]int{}
	for _, r := range after.rules {
		refs[r.id] = r.refs
	}
	if len(refs) != 4 || refs["one"] != 1 || refs["three"] != 0 || after.line("free").refs != 0 || after.line("p").refs != 1 || after.line("g").refs != 2 || after.automatic != before.automatic || after.active != before.active {
		t.Fatal("references or selection changed", refs)
	}
	empty := editTestApply(t, data, remove(bindingTarget{1, "two", "g"}, bindingTarget{0, "r", "other"}))
	p := editTestProfile(t, empty)
	if len(p.Scenarios[1].Bindings) != 0 || p.Scenarios[1].DefaultLineID != "direct" || p.FindRuleSet("three") == nil || p.FindLine("free") == nil {
		t.Fatal("shared resources or default lost")
	}
	editTestReject(t, strings.Replace(lib, "\"name\":\"Local\"", "\"name\":\"Local\",\"source\":{}", 1), change)
	editTestReject(t, interleavedFixture(t), remove(bindingTarget{0, "one", "direct"}, bindingTarget{1, "r", "other"}))
}

func TestRouteBatchAddMappings(t *testing.T) {
	lib := editTestApply(t, routeFixture(t), catalogEdit{op: "addBinding", id: "a", ruleID: "one", lineID: "g"})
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
	add := func(ids ...string) catalogEdit {
		return catalogEdit{op: "addBindings", id: "b", lineID: "free", ruleIDs: ids}
	}
	change := add("two", "one")
	off := change
	off.lineID = "off"
	bound := change
	bound.id = "a"
	for _, e := range []catalogEdit{add(), add("one", "unknown"), add("two", "two"), add("two", "r"), off, bound} {
		if _, err = c.commit(store, e, trayView{}); err == nil {
			t.Fatal("invalid batch saved")
		}
	}
	if _, err = c.commit(store, change, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal(err)
	}
	if data, err := store.Text(); err != nil || data != lib {
		t.Fatal("partial append")
	}
	if _, err = c.commit(store, change, trayView{}); err != nil {
		t.Fatal(err)
	}
	if _, err = c.commit(store, change, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal("stale batch")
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
	if err != nil || !slices.Equal(c.mappings["a"].bindings, after.mappings["a"].bindings) || !slices.Equal(after.mappings["b"].bindings, []bindingRow{{"r", "other", 0}, {"one", "free", 0}, {"two", "free", 0}}) {
		t.Fatal("wrong scene or order", err)
	}
	if after.active != c.active || after.automatic != c.automatic || after.scene("b").defaultID != c.scene("b").defaultID || after.line("free").refs != 2 || after.rules[0].refs != 2 {
		t.Fatal("changed selection or incorrect references")
	}
	editTestReject(t, strings.Replace(lib, "\"name\":\"Local\"", "\"name\":\"Local\",\"source\":{}", 1), change)
	editTestReject(t, interleavedFixture(t), add("two"))
}

func TestRouteMappingMove(t *testing.T) {
	lib := strings.Replace(interleavedFixture(t), `"match_order":["last","one","first"],`, "", 1)
	lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "b", ruleID: "two", lineID: "free"})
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
	move := func(rows ...bindingTarget) catalogEdit {
		return catalogEdit{op: "moveBinding", id: "b", bindingTargets: rows}
	}
	a, b, d := bindingTarget{0, "one", "direct"}, bindingTarget{1, "r", "other"}, bindingTarget{2, "two", "free"}
	for _, e := range []catalogEdit{move(), move(a), move(a, b, d), move(a, a), move(a, bindingTarget{3, "two", "free"}), move(bindingTarget{-1, "one", "direct"}, d), move(bindingTarget{0, "one", "free"}, d), move(a, bindingTarget{2, "two", "direct"}), move(a, bindingTarget{2, "one", "free"})} {
		if _, err = c.commit(store, e, trayView{}); err == nil {
			t.Fatal("accepted invalid move")
		}
	}
	editTestReject(t, interleavedFixture(t), move(a, b))
	editTestReject(t, strings.Replace(lib, `"name":"Local"`, `"name":"Local","source":{}`, 1), move(a, d))
	if _, err = c.commit(store, move(a, d), trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal(err)
	}
	if text, e := store.Text(); e != nil || text != lib {
		t.Fatal("invalid save")
	}
	if _, err = c.commit(store, move(a, d), trayView{}); err != nil {
		t.Fatal(err)
	}
	if _, err = c.commit(store, move(a, d), trayView{}); !errors.Is(err, errChanged) {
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
	orig := c.mappings["b"].bindings
	if !slices.Equal(after.mappings["b"].bindings, []bindingRow{orig[1], orig[2], orig[0]}) || after.active != c.active || after.scene("b").defaultID != c.scene("b").defaultID || after.line("free").refs != c.line("free").refs || !strings.Contains(text, `"condition_ids":["first","last"]`) {
		t.Fatal("lost order, references or condition")
	}
	back := editTestApply(t, text, move(bindingTarget{2, "one", "direct"}, bindingTarget{0, "r", "other"}))
	if got, err := projectLibrary(back); err != nil || !slices.Equal(got.mappings["b"].bindings, orig) {
		t.Fatal("reverse move")
	}
}

func TestRouteMemberMove(t *testing.T) {
	lib := strings.Replace(routeFixture(t), "\"lines\":[", "\"lines\":[{\"id\":\"z\",\"type\":\"trojan\",\"enabled\":true},", 1)
	lib = editTestApply(t, lib, catalogEdit{op: "addMember", id: "g", lineID: "z"})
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
	move := func(i int, id string, j int, to string) catalogEdit {
		return catalogEdit{op: "moveMember", id: "g", index: i, lineID: id, toIndex: j, toMember: to}
	}
	down := move(0, "p", 2, "z")
	up := move(2, "p", 0, "q")
	for _, e := range []catalogEdit{move(0, "p", 0, "p"), move(0, "p", -1, "z"), move(0, "p", 3, "z"), move(0, "q", 2, "z"), move(0, "p", 2, "q"), move(1, "missing", 2, "z")} {
		if _, err = c.commit(store, e, trayView{}); err == nil {
			t.Fatal("accepted invalid move")
		}
	}
	followed := strings.Replace(lib, "\"profiles\":[", "\"groupSources\":{\"g\":{\"profileID\":\"local\",\"followsMembers\":true,\"sourceMembers\":[\"p\",\"q\",\"z\"]}},\"profiles\":[", 1)
	editTestReject(t, followed, down)
	if _, err = c.commit(store, down, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal(err)
	}
	if data, e := store.Text(); e != nil || data != lib {
		t.Fatal("invalid move wrote to store")
	}
	if _, err = c.commit(store, down, trayView{}); err != nil {
		t.Fatal(err)
	}
	if _, err = c.commit(store, down, trayView{}); !errors.Is(err, errChanged) {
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
	if err != nil {
		t.Fatal(err)
	}
	group := editTestProfile(t, data).FindLine("g")
	if !slices.Equal(group.GroupMembers, []string{"q", "z", "p"}) || group.GroupDefault != "p" || group.GroupURL != "https://test.invalid/SENSITIVE" || !strings.Contains(data, "\"more\":9007199254740993") || after.latencyExit("g").description() != c.latencyExit("g").description() {
		t.Fatal("implicit outlet or settings changed")
	}
	if !slices.Equal(after.mappings["a"].bindings, c.mappings["a"].bindings) || !after.groups[0].referenced || after.line("p").refs != c.line("p").refs {
		t.Fatal("lost references")
	}
	for _, id := range []string{"z", ""} {
		next := editTestApply(t, data, catalogEdit{op: "chooseMember", id: "g", lineID: id})
		next = editTestApply(t, next, up)
		g := editTestProfile(t, next).FindLine("g")
		if !slices.Equal(g.GroupMembers, []string{"p", "q", "z"}) || g.GroupDefault != id || (g.Type == config.LineTypeURLTest) != (id == "") {
			t.Fatal("reverse move changed selection")
		}
	}
}

func TestMappingBrowserDefaultOutlet(t *testing.T) {
	lib := interleavedFixture(t)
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
	change := func(id, from, to string) catalogEdit {
		return catalogEdit{op: "defaultOutlet", id: id, previousLineID: from, lineID: to}
	}
	for _, e := range []catalogEdit{change("a", "direct", "off"), change("a", "g", "free"), change("b", "direct", "direct"), change("b", "direct", "missing"), change("missing", "direct", "g")} {
		editTestReject(t, lib, e)
	}
	editTestReject(t, strings.Replace(lib, "\"name\":\"Local\"", "\"name\":\"Local\",\"source\":{}", 1), change("a", "direct", "g"))
	empty := change("a", "direct", "free")
	bound := change("b", "direct", "g")
	if _, err = c.commit(store, empty, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal(err)
	}
	if data, e := store.Text(); e != nil || data != lib {
		t.Fatal("locked save")
	}
	updated, err := c.commit(store, empty, trayView{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.commit(store, bound, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal(err)
	}
	if _, err = updated.commit(store, bound, trayView{}); err != nil {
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
	if err != nil {
		t.Fatal(err)
	}
	if after.active != c.active || !after.automatic || after.scene("a").bindings != 0 || after.scene("a").vpnID != "free" || after.scene("b").defaultID != "g" || !slices.Equal(after.mappings["b"].bindings, c.mappings["b"].bindings) || !after.mappings["b"].interleaved || after.scene("b").activation.wifi != c.scene("b").activation.wifi {
		t.Fatal("unexpected scene change")
	}
	if !strings.Contains(data, "\"match_order\":[\"last\",\"one\",\"first\"]") || after.line("g").refs != c.line("g").refs+1 {
		t.Fatal("lost order or reference")
	}
	lib = editTestApply(t, routeFixture(t), catalogEdit{op: "addBinding", id: "a", ruleID: "one", lineID: "free"})
	lib = editTestApply(t, lib, change("a", "direct", "g"))
	if got, e := projectLibrary(lib); e != nil || got.scene("a").vpnID != "free" {
		t.Fatal("lost bound VPN")
	}
}

func TestRouteMemberReplace(t *testing.T) {
	base := strings.Replace(routeFixture(t), `"lines":[`, `"lines":[{"id":"z","type":"trojan","enabled":true},`, 1)
	base = editTestApply(t, base, catalogEdit{op: "addBinding", id: "a", ruleID: "one", lineID: "g"})
	replace := func(i int, old, newID string) catalogEdit {
		return catalogEdit{op: "replaceMember", id: "g", index: i, previousLineID: old, lineID: newID}
	}
	for _, tc := range []struct {
		name, selected, old, order, want string
		pos                              int
	}{
		{"implicit", "", "p", "z,q", "z", 0}, {"explicit", "q", "q", "p,z", "z", 1}, {"other", "q", "p", "z,q", "q", 0}, {"auto", "auto", "p", "z,q", "", 0}, {"single", "single", "p", "z", "z", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lib := base
			switch tc.selected {
			case "single":
				lib = editTestApply(t, lib, catalogEdit{op: "removeMember", id: "g", lineID: "q"})
			case "auto":
				lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g"})
			case "q":
				lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g", lineID: "q"})
			}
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
			e := replace(tc.pos, tc.old, "z")
			for _, bad := range []catalogEdit{replace(-1, "p", "z"), replace(1, "p", "z"), replace(0, "q", "z"), replace(0, "p", "p"), replace(0, "p", "g"), replace(0, "p", "off"), replace(0, "p", "other"), replace(0, "p", "free"), replace(0, "p", "missing")} {
				if _, err = c.commit(store, bad, trayView{}); err == nil {
					t.Fatal("invalid replacement")
				}
			}
			if _, err = c.commit(store, e, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
				t.Fatal(err)
			}
			if data, err := store.Text(); err != nil || data != lib {
				t.Fatal("unexpected write")
			}
			if _, err = c.commit(store, e, trayView{}); err != nil {
				t.Fatal(err)
			}
			if _, err = c.commit(store, e, trayView{}); !errors.Is(err, errChanged) {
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
			g := after.groups[0]
			if strings.Join(g.members, ",") != tc.order || g.selected != tc.want || g.automatic != c.groups[0].automatic || after.line(tc.old).id == "" || after.line(tc.old).refs != c.line(tc.old).refs-1 || after.line("z").refs != 1 || len(after.lineUses["g"]) != 1 || after.active != c.active || after.automatic != c.automatic || !g.customURL || !strings.Contains(text, `"more":9007199254740993`) {
				t.Fatal("replacement did not preserve state")
			}
		})
	}
	editTestReject(t, base, replace(0, "p", "q"))
	followed := strings.Replace(base, `"profiles":[`, `"groupSources":{"g":{"profileID":"local","followsMembers":true,"sourceMembers":["p","q"]}},"profiles":[`, 1)
	editTestReject(t, followed, replace(0, "p", "z"))
	nested := strings.Replace(base, `"groups":[`, `"groups":[{"id":"parent","type":"urltest","enabled":true,"group_members":["g"]},{"id":"child","type":"selector","enabled":true,"group_members":["z","direct"]},`, 1)
	editTestProfile(t, nested)
	for _, id := range []string{"direct", "child", "parent"} {
		editTestReject(t, nested, replace(0, "p", id))
	}
}

func TestRouteBatchReorder(t *testing.T) {
	lib := strings.Replace(interleavedFixture(t), `"match_order":["last","one","first"],`, "", 1)
	lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "b", ruleID: "two", lineID: "free"})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	a, b, d := bindingTarget{0, "one", "direct"}, bindingTarget{1, "r", "other"}, bindingTarget{2, "two", "free"}
	e := catalogEdit{op: "reorderBindings", id: "b", bindingTargets: []bindingTarget{b, a, d}}
	vpn, ok := c.proposedVPN(e)
	if !ok {
		t.Fatal("invalid preview")
	}
	next := editTestApply(t, lib, e)
	editTestPreserved(t, next)
	after, err := projectLibrary(next)
	orig := c.mappings["b"].bindings
	if err != nil || after.scene("b").vpnID != vpn || after.active != c.active || !slices.Equal(after.mappings["b"].bindings, []bindingRow{orig[1], orig[0], orig[2]}) || !strings.Contains(next, `"condition_ids":["first","last"]`) {
		t.Fatal("mapping loss", err)
	}
	editTestReject(t, next, e)
	editTestReject(t, strings.Replace(lib, `"name":"Local"`, `"name":"Local","source":{}`, 1), e)
	for _, order := range [][]bindingTarget{{a, b, d}, {b, a}, {b, b, d}, {d, b, {0, "one", "free"}}, {d, a, {4, "r", "other"}}} {
		e.bindingTargets = order
		editTestReject(t, lib, e)
		if _, ok := c.proposedVPN(e); ok {
			t.Fatal(order)
		}
	}
	e.bindingTargets = []bindingTarget{b, a}
	editTestReject(t, interleavedFixture(t), e)
	same := []config.RuleBinding{{RuleSetID: "one", LineID: "direct"}, {RuleSetID: "one", LineID: "direct"}}
	got, ok := reorderedBindings([]string{"first", "last"}, same, []bindingTarget{{1, "one", "direct"}, a})
	if !ok || !slices.Equal(got, []string{"last", "first"}) {
		t.Fatal(got)
	}
}
