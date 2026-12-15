package main

import (
	"fmt"
	"strings"
	"testing"
)

func groupBrowserFixture(t *testing.T) catalog {
	t.Helper()
	lib := strings.Replace(routeFixture(t), `"profiles":[`, `"groupSources":{"g":{"profileID":"local","followsMembers":true,"sourceMembers":["p","q"]}},"profiles":[`, 1)
	lib = strings.Replace(lib, `"name":"Local"`, `"name":"North","source":{"url":"https://source.invalid/SENSITIVE"}`, 1)
	lib = strings.Replace(lib, `"id":"p","type"`, `"id":"p","name":"River","type"`, 1)
	lib = strings.Replace(lib, `"groups":[`, `"groups":[{"id":"draft","name":"group","enabled":true,"type":"selector","group_members":[]},{"id":"auto","name":"group","enabled":true,"type":"urltest","group_members":["q"]},`, 1)
	c, err := projectLibrary(lib)
	if err != nil || len(c.groups) != 3 {
		t.Fatal("projection", err)
	}
	return c
}

func TestGroupBrowser(t *testing.T) {
	c := groupBrowserFixture(t)
	rows := c.groupChoices()
	if strings.Contains(fmt.Sprint(rows), "SENSITIVE") || c.line("draft").source != "" || c.line("g").source != "North" || !c.groups[2].followed {
		t.Fatal("source projection")
	}
	for query, want := range map[string]string{"GROUP north 订阅": "g", "固定 rIVer": "g", "自动选择": "auto", "空组": "draft"} {
		got := filterMembers(rows, query, nil, false)
		if len(got) != 1 || got[0].id != want || c.groups[got[0].ordinal-1].id != want {
			t.Fatalf("%s: %v", query, got)
		}
	}
	for _, choices := range [][]memberChoice{c.lineChoices(), c.outletChoices(""), c.memberChoices(c.groups[0]).available} {
		hits := filterMembers(choices, "group north", nil, false)
		if len(hits) != 1 || hits[0].id != "g" {
			t.Fatal(hits)
		}
	}
}

func TestGroupBrowserMemberDestinations(t *testing.T) {
	c := groupBrowserFixture(t)
	// Exercise an automatic ancestor with a nested selector and an unselected branch.
	c.groups = append(c.groups, groupRow{id: "inner", members: []string{"q"}}, groupRow{id: "parent", members: []string{"inner", "direct"}})
	c.lines = append(c.lines, lineRow{id: "inner", kind: "selector", enabled: true}, lineRow{id: "parent", kind: "selector", enabled: true})
	c.groups[1].members = append(c.groups[1].members, "inner")
	for _, l := range c.lines {
		rows, blocked := c.memberDestinations(l)
		if len(rows) != len(c.groups) || strings.Contains(fmt.Sprint(rows), "SENSITIVE") {
			t.Fatal("invalid projection")
		}
		for _, g := range c.groups {
			allowed := false
			for _, candidate := range c.memberChoices(g).available {
				if candidate.id == l.id {
					allowed = true
				}
			}
			if allowed != (blocked[g.id] == "") {
				t.Fatalf("F3 and F5 differ for %s in %s", l.id, g.id)
			}
		}
	}
	_, blocked := c.memberDestinations(c.line("direct"))
	if blocked["inner"] == "" || blocked["auto"] == "" || blocked["draft"] != "" || blocked["g"] == "" {
		t.Fatal("ancestor or subscription")
	}
	_, blocked = c.memberDestinations(c.line("parent"))
	if blocked["inner"] == "" || blocked["auto"] == "" {
		t.Fatal("cycle or direct subgroup")
	}
}

func TestGroupBrowserAppendSelection(t *testing.T) {
	lib := editTestApply(t, routeFixture(t), catalogEdit{op: "group", name: "New"})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	id := c.groups[len(c.groups)-1].id
	for _, line := range []string{"p", "q"} {
		_, blocked := c.memberDestinations(c.line(line))
		if blocked[id] != "" {
			t.Fatal("valid member blocked")
		}
		e := catalogEdit{op: "addMember", id: id, lineID: line}
		lib = editTestApply(t, lib, e)
		editTestReject(t, lib, e)
		after, err := projectLibrary(lib)
		if err != nil || after.active != c.active || after.automatic != c.automatic || after.line(line).refs != c.line(line).refs+1 || after.groups[len(after.groups)-1].selected != "p" {
			t.Fatal("wrong selection")
		}
		c = after
	}
	editTestPreserved(t, lib)
}
