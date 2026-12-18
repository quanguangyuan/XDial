package main

import (
	"fmt"
	"strings"
	"testing"
)

func sourceResourceFixture(t *testing.T) catalog {
	t.Helper()
	remote := strings.Replace(editRemote, `"id":"remote"`, `"id":"remote","name":"Local"`, 1)
	remote = strings.Replace(remote, `"lines":[`, `"rule_sets":[{"id":"ext","type":"manual","enabled":true}],"lines":[`, 1)
	lib := strings.Replace(routeFixture(t), `"profiles":[`, `"profiles":[`+remote+",", 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCatalogSourceResources(t *testing.T) {
	c := sourceResourceFixture(t)
	for _, s := range c.sources {
		lines, rules := c.sourceResources(s.ID, false), c.sourceResources(s.ID, true)
		if len(lines) != s.Lines || len(rules) != s.Rules || len(lines) == 0 || len(rules) == 0 {
			t.Fatal(s, len(lines), len(rules))
		}
		for _, l := range lines {
			if c.lines[l.ordinal-1].id != l.id || l.id == "g" || (l.id == "sub") != s.Remote || strings.Contains(l.label, ".invalid") {
				t.Fatal(l)
			}
		}
		for _, r := range rules {
			if c.rules[r.ordinal-1].id != r.id || (r.id == "ext") != s.Remote || strings.Contains(r.label, "SENSITIVE") || strings.Contains(r.label, ".invalid") {
				t.Fatal(r)
			}
		}
	}
	rows := c.sourceResources("local", true)
	hits := filterNumberedRows(rows, fmt.Sprintf("#%d 远程规则", rows[1].ordinal), nil, false)
	if len(hits) != 1 || hits[0].id != "two" || len(c.sourceResources("", false)) != 0 || len(c.sourceResources("missing", true)) != 0 {
		t.Fatal(hits)
	}
}
