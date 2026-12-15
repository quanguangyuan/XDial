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
	e, pages, ok := c.ruleOutletDraft(r, uses, target, []string{"1", "2"})
	body := strings.Join(pages, "\n")
	if !ok || len(pages) != 2 || !strings.Contains(body, "场景 2") || strings.Contains(body, "SENSITIVE") {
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

func TestRuleBrowserOutletPages(t *testing.T) {
	c, _ := ruleOutletFixture(t)
	m := c.mappings["a"]
	for len(m.bindings) < 13 {
		m.bindings = append(m.bindings, bindingRow{rule: "r", line: "q", conditions: 2})
	}
	c.mappings["a"] = m
	r := c.rules[2]
	r.label = strings.Repeat("测试🌐", 100)
	uses := c.ruleUses(r.id)
	ids := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14"}
	e, pages, ok := c.ruleOutletDraft(r, uses, c.lineChoices()[0], ids)
	if !ok || len(pages) != 4 || len(e.sceneBindings["a"]) != 13 || len(e.sceneBindings["b"]) != 1 {
		t.Fatal(len(pages))
	}
	for i, page := range pages {
		if strings.Count(page, "引用 #") != []int{6, 6, 1, 1}[i] || !strings.Contains(page, "保存后") || strings.Contains(page, "确认保存") || strings.Contains(page, "�") || !strings.Contains(page, "…") {
			t.Fatal(page)
		}
	}
	if !strings.Contains(pages[2], "引用 #13 · 映射 13") || !strings.Contains(pages[3], "引用 #14 · 映射 1") {
		t.Fatal("reference numbering")
	}
}
