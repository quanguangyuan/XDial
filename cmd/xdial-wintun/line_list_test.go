package main

import (
	"fmt"
	"strings"
	"testing"
)

func pagedLineCatalog() catalog {
	c := catalog{active: "s", scenes: []sceneRow{{id: "s", defaultID: "1", vpnID: "28"}}}
	c.groups = []groupRow{{id: "group"}}
	for i := 1; i <= 30; i++ {
		l := lineRow{id: fmt.Sprint(i), name: "同名", enabled: i > 2, kind: "trojan"}
		if i == 28 {
			l.kind = "vpn"
			l.server = "hidden.invalid"
		}
		c.lines = append(c.lines, l)
	}
	return c
}
func TestLineListPages(t *testing.T) {
	c := pagedLineCatalog()
	b := c.lineList()
	step := 0
	current := func() bool { return true }
	got := b.choose(c, true, current, func(items []menuItem) int {
		step++
		if !items[3].disabled || !items[6].disabled || !items[7].disabled || strings.Contains(fmt.Sprint(items), ".invalid") {
			t.Fatal(items)
		}
		switch step {
		case 1:
			return 1
		case 2:
			if !items[8].disabled || !strings.Contains(items[10].title, "#28") || !strings.HasPrefix(items[11].title, "3.") {
				t.Fatal(items)
			}
			return 10
		case 3:
			if !items[9].disabled || !items[10].disabled || !items[12].checked || !strings.HasPrefix(items[12].title, "28.") {
				t.Fatal(items)
			}
			return 12
		}
		t.Fatal("unexpected menu")
		return -1
	}, func(string) string { return "状态=启用" })
	if got.row.ordinal != 28 || got.row.id != "28" {
		t.Fatal(got)
	}
	got = b.choose(c, false, current, func(items []menuItem) int {
		step++
		switch step {
		case 4:
			if !items[12].checked {
				t.Fatal("lost page")
			}
			return 8
		case 5:
			return 1
		case 6:
			if !items[10].disabled || !strings.Contains(items[10].title, "不在结果") || !items[8].disabled {
				t.Fatal(items)
			}
			return 9
		case 7:
			return 11
		}
		t.Fatal("extra menu")
		return -1
	}, func(q string) string {
		if q != "状态=启用" {
			t.Fatal(q)
		}
		return "状态=启用 协议=trojan"
	})
	if got.row.id != "15" || got.row.ordinal != 15 {
		t.Fatal(got)
	}
}
func TestLineListBatchScope(t *testing.T) {
	c := pagedLineCatalog()
	b := c.lineList()
	current := func() bool { return true }
	for index, action := range []string{"all", "filtered", "createGroup", "appendGroup"} {
		step := 0
		got := b.choose(c, false, current, func(items []menuItem) int {
			step++
			if index == 0 && step == 1 {
				return 1
			}
			if index == 0 && step == 2 {
				return 9
			}
			if !strings.HasPrefix(items[11].title, "15.") || !strings.Contains(items[6].title, "27 条") {
				t.Fatal(items)
			}
			return index + 4
		}, func(string) string { return "协议=trojan 状态=启用" })
		if got.action != action {
			t.Fatal(got.action)
		}
		if action == "all" {
			if len(got.scope) != 30 {
				t.Fatal("lost full list")
			}
			continue
		}
		opts := scopeGroupOptions(c.memberChoices(groupRow{}), got.scope)
		if len(opts.available) != 27 || opts.available[0].ordinal != 3 || opts.available[26].id != "30" || len(opts.blocked) != 0 {
			t.Fatal("scope changed across pages")
		}
	}
	for _, choice := range []int{3, 6, 7} {
		if got := b.choose(c, true, current, func([]menuItem) int { return choice }, nil); got.action != "" {
			t.Fatal("locked write")
		}
	}
	live := true
	if got := b.choose(c, false, func() bool { return live }, func([]menuItem) int { live = false; return 11 }, nil); got.action != "" {
		t.Fatal("stale choice")
	}
}
