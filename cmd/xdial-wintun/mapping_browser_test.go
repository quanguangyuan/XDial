package main

import (
	"strings"
	"testing"
)

func TestMappingBrowserIdentity(t *testing.T) {
	c := catalog{lines: []lineRow{{id: "east", name: "Shared", source: "East", kind: "vpn", enabled: true}, {id: "west", name: "Shared", source: "West", kind: "vpn", enabled: true, server: "hidden.invalid"}}}
	c.mappings = map[string]mappingRow{"s": {bindings: []bindingRow{{"r", "east", 2}, {"hidden", "east", 0}, {"r", "west", 1}}}}
	rows := c.mappingChoices("s", map[string]string{"r": "Sites · Source", "hidden": "Other"})
	hits := filterMembers(rows, "sites WEST vpn", nil, false)
	if len(hits) != 1 || hits[0].ordinal != 3 || hits[0].id != "r" || !strings.Contains(hits[0].label, "1 个条件") || len(filterMembers(rows, "hidden.invalid", nil, false)) != 0 {
		t.Fatal(hits)
	}
	if len(filterMembers(rows, "sites", nil, false)) != 2 || rows[1].ordinal != 2 {
		t.Fatal("order changed")
	}
}
