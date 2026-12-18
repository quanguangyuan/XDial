package main

import (
	"strings"
	"testing"
)

func longMappingFixture() (catalog, []memberChoice) {
	c := ruleUseFixture()
	var m mappingRow
	for n := 1; n <= 25; n++ {
		b := bindingRow{"east", "p", 1}
		if n%2 == 0 {
			b.rule = "west"
		}
		m.bindings = append(m.bindings, b)
	}
	c.mappings["a"] = m
	return c, c.mappingChoices("a", map[string]string{"east": "Match", "west": "Hidden"})
}

func TestMappingPageReferenceAndSource(t *testing.T) {
	c, all := longMappingFixture()
	rows := c.filterMappings("a", all, "规则=#1")
	if len(rows) != 13 || mappingOffset(rows, 25) != 12 || mappingOffset(rows, 24) != -1 {
		t.Fatal(rows)
	}
	p := newMappingPage(rows, 0, 25, 24)
	if len(p.rows) != 12 || !p.nav[0].disabled || p.nav[1].disabled || p.offsets[2] != 12 || !p.nav[3].disabled || !strings.Contains(p.nav[3].title, "不在筛选结果中") {
		t.Fatal(p)
	}
	p = newMappingPage(rows, p.offsets[2], 25, 1)
	if len(p.rows) != 1 || p.rows[0] != all[24] || !p.nav[1].disabled || !p.nav[2].disabled || p.nav[3].disabled || p.offsets[3] != 0 {
		t.Fatal(p)
	}
	p = newMappingPage(all, 12, 25, 25)
	if len(p.nav) != 3 || p.offsets[2] != 24 || p.rows[0].ordinal != 13 {
		t.Fatal(p)
	}
}

func TestMappingPageSelectedShrinks(t *testing.T) {
	_, all := longMappingFixture()
	for n := len(all); n >= 0; n-- {
		p := newMappingPage(all[:n], 24, 0, 0)
		if n == 0 {
			if len(p.rows) != 0 || len(p.nav) != 0 {
				t.Fatal(p)
			}
			continue
		}
		if len(p.rows) != (n-1)%12+1 || p.rows[len(p.rows)-1] != all[n-1] || (len(p.nav) > 0) != (n > 12) {
			t.Fatal(n, p)
		}
	}
}
