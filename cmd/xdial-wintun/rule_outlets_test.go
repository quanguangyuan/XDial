package main

import (
	"strings"
	"testing"
)

func ruleOutletFixture(t *testing.T) (catalog, string) {
	lib := strings.Replace(routeFixture(t), `"name":"A"`, `"name":"A","bindings":[{"rule_set_id":"r","line_id":"q"}]`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	return c, lib
}
func TestRuleBrowserOutlets(t *testing.T) {
	c, lib := ruleOutletFixture(t)
	uses := c.ruleUses("r")
	r := c.rules[2]
	target := c.lineChoices()[0]
	e, body, ok := c.ruleOutletDraft(r, uses, target, []string{"1", "2"})
	if !ok || !strings.Contains(body, "场景 2") || strings.Contains(body, "SENSITIVE") {
		t.Fatal(body)
	}
	next := editTestApply(t, lib, e)
	editTestPreserved(t, next)
	after, err := projectLibrary(next)
	if err != nil || after.active != c.active || after.automatic != c.automatic || len(after.ruleOutletOptions(after.ruleUses("r"), target).blocked) != 2 {
		t.Fatal(err)
	}
	editTestReject(t, next, e)
	remote := strings.Replace(strings.Replace(lib, `"profiles":[`, `"profiles":[`+editRemote+",", 1), `"b":"local"`, `"b":"remote"`, 1)
	editTestReject(t, remote, e)
	e.sceneBindings["b"][0].index = 9
	editTestReject(t, lib, e)
	c = ruleUseFixture()
	u := c.ruleUses("east")
	opts := c.ruleOutletOptions(u, c.lineChoices()[0])
	if len(opts.blocked) != 2 || len(opts.available) != 1 || opts.available[0].ordinal != 3 {
		t.Fatal(opts)
	}
	m := c.mappings["a"]
	m.remote = false
	c.mappings["a"] = m
	draft, _, ok := c.ruleOutletDraft(c.rules[0], u, c.lineChoices()[0], []string{"2"})
	if !ok || draft.sceneBindings["a"][0].index != 2 {
		t.Fatal("lost condition position")
	}
}
