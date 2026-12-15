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
