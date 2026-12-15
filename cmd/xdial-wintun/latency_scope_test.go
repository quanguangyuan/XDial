package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

func TestRouteLatencyScope(t *testing.T) {
	// Two subgroups share a leaf. Selection and search must never change
	// either group's membership or make the full group follow the filter.
	c := catalog{lines: []lineRow{
		{id: "direct", kind: config.LineTypeDirect, enabled: true, standalone: true, name: "Local"},
		{id: "preview", kind: config.LineTypeTrojan, enabled: true, standalone: true, name: "Same", source: "East"},
		{id: "proxy-x", kind: config.LineTypeVMess, enabled: true, standalone: true, name: "Same", source: "West"},
		{id: "off", kind: config.LineTypeAnyTLS, standalone: true, name: "Disabled"},
		{id: "partial", kind: config.LineTypeTrojan, enabled: true, name: "Draft"},
		{id: "parent", kind: config.LineTypeSelector, enabled: true, name: "Parent"},
		{id: "alpha", kind: config.LineTypeSelector, enabled: true, name: "Alpha"},
		{id: "beta", kind: config.LineTypeURLTest, enabled: true, name: "Beta"},
		{id: "vpn", kind: config.LineTypeVPN, enabled: true, server: "hidden.invalid"},
		{id: "tail", kind: config.LineTypeTailscale, enabled: true},
		{id: "empty", kind: config.LineTypeSelector, enabled: true, emptyGroup: true},
	}}
	c.groups = []groupRow{
		{id: "parent", members: []string{"alpha", "beta"}, selected: "alpha"},
		{id: "alpha", members: []string{"preview", "direct"}, selected: "direct"},
		{id: "beta", members: []string{"preview", "proxy-x"}, automatic: true},
	}
	all := []memberChoice{{"alpha", "Alpha", 1}, {"beta", "Beta", 2}, {"off", "Disabled", 3}, {"partial", "Draft", 4}}
	full := c.latencyScope(all)
	if full.candidates != 3 || full.connection != 0 || full.unavailable != 2 || len(full.rows) != 5 {
		t.Fatal(full)
	}
	visible := filterMembers(all, "BETA", nil, false)
	filtered := c.latencyScope(visible)
	if filtered.candidates != 2 || filtered.unavailable != 0 || len(filtered.rows) != 2 || !strings.Contains(filtered.rows[0], "East") || !strings.Contains(filtered.rows[1], "West") {
		t.Fatal(filtered)
	}
	if !slices.Equal(c.latencyScope(all).rows, full.rows) || len(c.latencyScope(filterMembers(all, "no matches", nil, false)).rows) != 0 {
		t.Fatal("filter changed scope")
	}
	nested := c.latencyScope([]memberChoice{{id: "parent"}, {id: "alpha"}})
	if nested.candidates != 3 || len(nested.rows) != 3 || nested.unavailable != 0 {
		t.Fatal("nested selection missed a leaf", nested)
	}
	whole := c.latencyScope([]memberChoice{{id: "vpn"}, {id: "tail"}, {id: "empty"}, {id: "missing"}, {id: "vpn"}})
	if whole.connection != 2 || whole.unavailable != 2 || whole.candidates != 0 || len(whole.rows) != 4 || strings.Contains(fmt.Sprint(whole), "hidden.invalid") {
		t.Fatal("wrong requirements or endpoint disclosure")
	}
}

func TestRouteLatencyProjection(t *testing.T) {
	lib := routeFixture(t)
	lib = strings.Replace(lib, `"id":"p","type":"trojan"`, `"id":"p","type":"trojan","trojan_server":"probe.invalid","trojan_port":443,"trojan_password":"memory-only"`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	result := c.latencyScope([]memberChoice{{id: "g"}, {id: "p"}})
	if result.candidates != 1 || result.unavailable != 1 || len(result.rows) != 2 {
		t.Fatal(result)
	}
	for _, hidden := range []string{"probe.invalid", "memory-only", "SENSITIVE"} {
		if strings.Contains(fmt.Sprint(c, result), hidden) {
			t.Fatal("unexpected private field")
		}
	}
	if !standaloneCandidate(&config.Line{Type: config.LineTypeDirect}) || standaloneCandidate(&config.Line{Type: config.LineTypeVPN}) {
		t.Fatal("wrong capabilities")
	}
}

func TestRouteLatencySingleExit(t *testing.T) {
	lib := routeFixture(t)
	read := func() catalog {
		t.Helper()
		c, err := projectLibrary(lib)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := read()
	// The shared projection selects the first member for an implicit selector.
	if g := c.latencyExit("g"); len(g.scope.rows) != 1 || !strings.Contains(g.scope.rows[0], "trojan") {
		t.Fatal("implicit selection", g)
	}
	lib = editTestApply(t, lib, catalogEdit{op: "memberUp", id: "g", lineID: "q"})
	if g := read().latencyExit("g"); len(g.scope.rows) != 1 || !strings.Contains(g.scope.rows[0], "trojan") {
		t.Fatal("reordering changed selection")
	}
	lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g", lineID: "q"})
	lib = editTestApply(t, lib, catalogEdit{op: "group", name: "Outer"})
	outer := read().groups[1].id
	lib = editTestApply(t, lib, catalogEdit{op: "addMember", id: outer, lineID: "g"})
	c = read()
	one := c.latencyExit(outer)
	if len(one.path) != 2 || len(one.scope.rows) != 1 || !strings.Contains(one.scope.rows[0], "vmess") || one.scope.unavailable != 1 {
		t.Fatal("nested selection", one)
	}
	if full := c.latencyScope([]memberChoice{{id: outer}}); len(full.rows) != 2 {
		t.Fatal("group scope changed")
	}
	lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g"})
	c = read()
	auto := c.latencyExit(outer)
	if len(auto.scope.rows) != 0 || !strings.Contains(auto.reason, "优选结果") || len(auto.path) != 2 {
		t.Fatal("automatic group inferred a member")
	}
	for _, body := range []string{one.description(), auto.description(), c.latencyExit("free").description()} {
		if strings.Contains(body, "SENSITIVE") || strings.Contains(body, "one.invalid") || !strings.Contains(body, "未测速") {
			t.Fatal("unsafe preview")
		}
	}
	if c.latencyExit("free").scope.connection != 1 || c.latencyExit("direct").scope.candidates != 1 || c.latencyExit("off").scope.unavailable != 1 {
		t.Fatal("single line classification")
	}
}

func TestRouteLatencySingleInvalid(t *testing.T) {
	c := catalog{lines: []lineRow{{id: "g", kind: config.LineTypeSelector, enabled: true}, {id: "a", kind: config.LineTypeURLTest, enabled: true}, {id: "d", kind: config.LineTypeSelector}, {id: "outside", kind: config.LineTypeDirect, enabled: true, standalone: true}}}
	for _, g := range []groupRow{
		{id: "g"},
		{id: "g", members: []string{"g"}, selected: "g"},
		{id: "g", members: []string{"missing"}, selected: "missing"},
		{id: "g", members: []string{"missing"}, selected: "outside"},
		{id: "a", members: []string{"outside"}, selected: "outside", automatic: true},
		{id: "d", members: []string{"outside"}, selected: "outside"},
	} {
		c.groups = []groupRow{g}
		if got := c.latencyExit(g.id); got.reason == "" || len(got.scope.rows) != 0 {
			t.Fatal("invalid selection allowed", got)
		}
	}
}
