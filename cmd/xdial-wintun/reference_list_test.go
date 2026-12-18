package main

import (
	"strings"
	"testing"
)

func referenceListFixture() (catalog, []lineUse) {
	c := catalog{active: "a"}
	c.mappings = map[string]mappingRow{"a": {source: "Local"}, "b": {source: "Local", remote: true}}
	uses := []lineUse{{label: "下载线路"}, {label: "成员", kind: "group", owner: "a", index: 1}, {label: "默认线路", kind: "default", owner: "a", index: -1}}
	for i := 0; i < 15; i++ {
		for _, owner := range []string{"b", "a"} {
			uses = append(uses, lineUse{label: "同名 · 映射", kind: "mapping", owner: owner, index: i*2 + 1})
		}
	}
	return c, uses
}

func TestReferenceListPages(t *testing.T) {
	c, uses := referenceListFixture()
	step := 0
	got := c.pickReference("引用", "暂无", uses, func() bool { return true }, func(items []menuItem) int {
		step++
		if !items[4].disabled || items[4].title != "详情" {
			t.Fatal("lost details")
		}
		switch step {
		case 1:
			if len(items) != 20 || !items[8].disabled || items[9].checked || !items[10].checked || !strings.Contains(items[5].title, "16 处") {
				t.Fatal(items)
			}
			return 2
		case 2:
			if !strings.Contains(items[2].title, "30/33") || !items[6].disabled || !strings.Contains(items[8].title, "订阅只读") {
				t.Fatal(items)
			}
			return 7
		case 3:
			if !strings.Contains(items[7].title, "2/3") {
				t.Fatal(items)
			}
			return 5
		case 4:
			if !items[5].checked || !items[6].disabled || !strings.Contains(items[7].title, "1/2") {
				t.Fatal(items)
			}
			for _, v := range items[8:] {
				if !v.checked {
					t.Fatal("wrong owner")
				}
			}
			return 7
		case 5:
			if len(items) != 11 || !items[7].disabled {
				t.Fatal(items)
			}
			return 5
		case 6:
			if items[5].checked || !strings.Contains(items[7].title, "2/3") {
				t.Fatal(items)
			}
			return 7
		case 7:
			if len(items) != 14 || !items[7].disabled || !items[13].checked {
				t.Fatal(items)
			}
			return 13
		}
		t.Fatal("extra picker")
		return -1
	}, func(string) string { return "同名 Local" }, "详情")
	if got != uses[32] || got.owner != "a" || got.index != 29 {
		t.Fatal(got)
	}
}

func TestReferenceListFilterAndGuards(t *testing.T) {
	c, uses := referenceListFixture()
	step := 0
	got := c.pickReference("引用", "暂无", uses, func() bool { return true }, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 6
		case 2:
			return 4
		case 3:
			return 2
		case 4:
			if len(items) != 6 || items[4].disabled || !items[4].checked || !items[5].disabled {
				t.Fatal(items)
			}
			return 4
		case 5:
			if !items[4].disabled || !items[5].disabled {
				t.Fatal(items)
			}
			return 6
		case 6:
			return 2 // cancelled search preserves page
		case 7:
			if !strings.Contains(items[6].title, "2/2") {
				t.Fatal(items)
			}
			return 3
		case 8:
			if !items[5].disabled || !items[7].disabled {
				t.Fatal(items)
			}
			return 7 // download only
		}
		t.Fatal("extra picker")
		return -1
	}, func(string) string { return "订阅只读" })
	if got != (lineUse{}) || step != 8 {
		t.Fatal(got, step)
	}
	valid := true
	got = c.pickReference("引用", "暂无", uses, func() bool { return valid }, func(items []menuItem) int { valid = false; return 10 }, nil)
	if got != (lineUse{}) {
		t.Fatal("stale selection")
	}
}
