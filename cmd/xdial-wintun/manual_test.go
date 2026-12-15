package main

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/windowsdesktop"
)

func TestManualTokens(t *testing.T) {
	for _, tc := range []struct {
		input string
		ip    bool
		want  []string
	}{
		{"EXAMPLE.invalid.，example.invalid\r\n例子.测试", false, []string{"example.invalid", "xn--fsqu00a.xn--0zwm56d"}},
		{"192.0.2.1, 192.0.2.1/32\n2001:db8::1 2001:db8::/48", true, []string{"192.0.2.1/32", "2001:db8::1/128", "2001:db8::/48"}},
	} {
		v, e := manualTokens(tc.input, tc.ip)
		if e != nil || !slices.Equal(v, tc.want) {
			t.Fatal(v, e)
		}
	}
	for _, s := range []string{"https://x.invalid", "*.invalid", "x.invalid:80", "127.0.0.1", "x..invalid", "x@host.invalid", "-bad.invalid", "x.invalid/path", "192.0.2.0/24"} {
		if _, err := manualTokens(s, false); err == nil {
			t.Fatal("accepted invalid domain", s)
		}
	}
	for _, s := range []string{"192.0.2.1/24", "10.0.1.0/33", "fe80::1%en0", "::ffff:192.0.2.2", "192.0.2.256", "example.invalid"} {
		if _, err := manualTokens(s, true); err == nil {
			t.Fatal("accepted invalid network", s)
		}
	}
}
func TestManualRuleLifecycle(t *testing.T) {
	lib, e := sampleLibrary()
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	keys := &windowsdesktop.MemoryKeys{}
	store, e := windowsdesktop.LoadOrCreate(dir, keys)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.Save(lib); e != nil {
		t.Fatal(e)
	}
	c, e := projectLibrary(lib)
	if e != nil {
		t.Fatal(e)
	}
	before := c
	change := catalogEdit{op: "manualRule", name: "New", domains: "one.invalid\r\ntwo.invalid", enabled: true}
	if _, e = c.commit(store, change, trayView{phase: trayOnline}); !errors.Is(e, errLocked) {
		t.Fatal("online edit")
	}
	commit := func(edit catalogEdit) {
		t.Helper()
		c, e = c.commit(store, edit, trayView{})
		if e != nil {
			t.Fatal(edit.op, e)
		}
	}
	commit(change)
	id := c.rules[len(c.rules)-1].id
	if _, e = before.commit(store, change, trayView{}); !errors.Is(e, errChanged) {
		t.Fatal("stale edit")
	}
	commit(catalogEdit{op: "addBinding", id: "direct-scene", ruleID: id, lineID: "example-vpn"})
	fresh, e := windowsdesktop.Load(dir, keys)
	if e != nil {
		t.Fatal(e)
	}
	next, e := fresh.Text()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = before.manualDraft(next, id); !errors.Is(e, errChanged) {
		t.Fatal("stale draft")
	}
	draft, e := c.manualDraft(next, id)
	if e != nil || draft.domains != change.domains || draft.name != "New" || !draft.enabled || strings.Contains(fmt.Sprint(c), "one.invalid") {
		t.Fatal("draft or projection")
	}
	body, e := c.scenarioPlan(next, "direct-scene", netip.Prefix{})
	if e != nil || !strings.Contains(body, "域名后缀 → VPN DNS") {
		t.Fatal(body, e)
	}
	if c.rules[len(c.rules)-1].refs != 1 {
		t.Fatal("inactive references")
	}
	draft.enabled = false
	editTestReject(t, next, draft)
	editTestReject(t, next, catalogEdit{op: "removeRule", id: id})
	draft.enabled = true
	draft.domains = ""
	draft.networks = "192.0.2.0/24"
	draft.name = "Networks"
	commit(draft)
	next, e = store.Text()
	if e != nil {
		t.Fatal(e)
	}
	body, e = c.scenarioPlan(next, "direct-scene", netip.Prefix{})
	if e != nil || !strings.Contains(body, "网段 → VPN") || strings.Contains(body, "域名后缀 → VPN DNS") {
		t.Fatal(body, e)
	}
	commit(catalogEdit{op: "removeBinding", id: "direct-scene", ruleID: id})
	draft.enabled = false
	commit(draft)
	commit(catalogEdit{op: "removeRule", id: id})
	if len(c.rules) != len(before.rules) || c.active != before.active {
		t.Fatal("deletion")
	}
}
func TestManualRuleOwnership(t *testing.T) {
	lib := strings.Replace(editFixture, `"id":"r","type":"manual"`, `"id":"r","extra":9007199254740993,"type":"manual"`, 1)
	lib = strings.Replace(lib, `"profiles":[`, `"profiles":[{"id":"another","profile":{"lines":[],"rule_sets":[]}},`, 1)
	lib = strings.Replace(lib, `"editingProfileID":"local"`, `"editingProfileID":"another"`, 1)
	edit := catalogEdit{op: "manualRule", id: "r", name: "Updated", domains: "x.invalid", enabled: true}
	out := editTestApply(t, lib, edit)
	editTestPreserved(t, out)
	if !strings.Contains(out, `"extra":9007199254740993`) || !strings.Contains(out, `"rule_sets":[]`) {
		t.Fatal("rule moved or lost metadata")
	}
	for _, other := range []string{strings.Replace(lib, `"name":"Local"`, `"name":"Local","source":{}`, 1), strings.Replace(lib, `"id":"r"`, `"id":"r","invert":true`, 1)} {
		editTestReject(t, other, edit)
		c, e := projectLibrary(other)
		if e != nil || c.rules[0].editable {
			t.Fatal("read only")
		}
	}
	for _, bad := range []catalogEdit{{op: "manualRule", name: "Empty"}, {op: "manualRule", name: "Bad", networks: "SENSITIVE"}, {op: "manualRule", name: "X", domains: "https://SENSITIVE.invalid"}, {op: "removeRule", id: "unknown"}} {
		editTestReject(t, lib, bad)
	}
}

func TestManualCopy(t *testing.T) {
	lib := strings.Replace(editFixture, "\"profiles\":[", "\"profiles\":[{\"id\":\"alternate\",\"profile\":{\"lines\":[],\"rule_sets\":[]}},", 1)
	lib = strings.Replace(lib, "\"editingProfileID\":\"local\"", "\"editingProfileID\":\"alternate\"", 1)
	lib = strings.Replace(lib, "\"id\":\"r\",\"type\":\"manual\"", "\"id\":\"r\",\"extra\":9007199254740993,\"type\":\"manual\"", 1)
	lib = editTestApply(t, lib, catalogEdit{op: "manualRule", id: "r", name: "Original", enabled: true, networks: "192.0.2.0/24 198.51.100.9", invert: true})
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
	change := catalogEdit{op: "copyRule", id: "r", name: "  New  ", domains: "ignored.invalid"}
	if _, err = c.commit(store, change, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal(err)
	}
	if _, err = c.commit(store, catalogEdit{op: "copyRule", id: "r", name: " original "}, trayView{}); !errors.Is(err, errRuleCopyName) {
		t.Fatal(err)
	}
	if text, e := store.Text(); e != nil || text != lib {
		t.Fatal("invalid save")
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
	if err != nil || len(after.rules) != 2 {
		t.Fatal("projection", err)
	}
	clone := after.rules[1]
	if clone.id == "r" || clone.id == "" || clone.refs != 0 || after.rules[0].refs != 1 || !clone.editable || !strings.Contains(clone.label, "Local") || !strings.Contains(data, "\"rule_sets\":[]") || strings.Count(data, "\"extra\":9007199254740993") != 1 || strings.Contains(data, "ignored.invalid") {
		t.Fatal("rule copied to wrong source or excess fields")
	}
	if after.active != c.active || after.automatic != c.automatic || !slices.Equal(after.mappings["b"].bindings, c.mappings["b"].bindings) {
		t.Fatal("changed scene")
	}
	draft, err := after.manualDraft(data, clone.id)
	if err != nil || draft.name != "New" || !draft.invert || !draft.enabled || draft.domains != "" || draft.networks != "192.0.2.0/24\r\n198.51.100.9/32" {
		t.Fatal("lost exclusion")
	}
	draft.domains = "example.invalid"
	draft.networks = "2001:db8::/48"
	draft.invert = false
	draft.enabled = false
	data = editTestApply(t, data, draft)
	data = editTestApply(t, data, catalogEdit{op: "copyRule", id: clone.id, name: "Third"})
	p := editTestProfile(t, data)
	third := p.RuleSets[2]
	if !p.FindRuleSet("r").Invert || !p.FindRuleSet("r").Enabled || third.Enabled || third.Invert || !slices.Equal(third.Domains, []string{"example.invalid"}) || !slices.Equal(third.CIDRs, []string{"2001:db8::/48"}) {
		t.Fatal("copy changed original or lost conditions")
	}
	data = editTestApply(t, data, catalogEdit{op: "removeRule", id: clone.id})
	editTestReject(t, data, catalogEdit{op: "removeRule", id: "r"})
}

func TestManualCopyReject(t *testing.T) {
	lib := routeFixture(t)
	for _, id := range []string{"", "missing", "two"} {
		editTestReject(t, lib, catalogEdit{op: "copyRule", id: id, name: "Copy"})
	}
	for _, name := range []string{" ", "bad\nname"} {
		editTestReject(t, lib, catalogEdit{op: "copyRule", id: "one", name: name})
	}
	change := catalogEdit{op: "copyRule", id: "r", name: "Copy"}
	editTestReject(t, interleavedFixture(t), change)
	editTestReject(t, strings.Replace(lib, "\"name\":\"Local\"", "\"name\":\"Local\",\"source\":{}", 1), change)
}

func TestManualCrossSourceCopy(t *testing.T) {
	extra := `{"id":"dest","name":"Local","futureDest":true,"profile":{"lines":[],"rule_sets":[{"id":"taken","name":"Taken","type":"manual","enabled":true}]}}`
	lib := strings.Replace(editFixture, `"profiles":[`, `"profiles":[`+editRemote+","+extra+",", 1)
	lib = strings.Replace(lib, `"id":"r","type":"manual"`, `"id":"r","originalOnly":true,"type":"manual"`, 1)
	lib = editTestApply(t, lib, catalogEdit{op: "manualRule", id: "r", name: "Original", enabled: true, invert: true, networks: "192.0.2.0/24"})
	lib = editTestApply(t, lib, catalogEdit{op: "selectSource", id: "remote"})
	before, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	e := catalogEdit{op: "copyRule", id: "r", name: "Original", targetSourceID: "dest", index: 1}
	bad := e
	bad.name = " taken "
	if _, err = editLibrary(lib, bad); !errors.Is(err, errRuleCopyName) {
		t.Fatal("wrong name scope", err)
	}
	bad = e
	bad.index = 0
	editTestReject(t, lib, bad)
	bad.targetSourceID = "remote"
	editTestReject(t, lib, bad)
	bad = e
	bad.index = 3
	editTestReject(t, lib, bad)
	keys := &windowsdesktop.MemoryKeys{}
	dir := t.TempDir()
	s, err := windowsdesktop.LoadOrCreate(dir, keys)
	if err != nil || s.Save(lib) != nil {
		t.Fatal("setup")
	}
	after, err := before.commit(s, e, trayView{})
	if err != nil {
		t.Fatal(err)
	}
	if after.editorID != "remote" || !after.remoteEditor || after.active != before.active || after.automatic != before.automatic || after.sources[1].Rules != 2 || after.sources[2] != before.sources[2] || after.mappings["b"].bindings[0].rule != "r" {
		t.Fatal("ownership or binding changed")
	}
	if _, err = before.commit(s, e, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal("stale copy")
	}
	opened, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	text, err := opened.Text()
	if err != nil || after.checkSnapshot(text) != nil || strings.Count(text, `"originalOnly":true`) != 1 || !strings.Contains(text, `"futureDest":true`) {
		t.Fatal("unexpected metadata")
	}
	editTestPreserved(t, text)
	rows := after.sourceResources("dest", true)
	if len(rows) != 2 || rows[0].id != "taken" || rows[1].id == "r" || len(after.ruleUses(rows[1].id)) != 0 {
		t.Fatal("unexpected reference")
	}
	draft, err := after.manualDraft(text, rows[1].id)
	if err != nil || !draft.invert || !draft.enabled || draft.networks != "192.0.2.0/24" {
		t.Fatal("copy lost conditions", err)
	}
}
