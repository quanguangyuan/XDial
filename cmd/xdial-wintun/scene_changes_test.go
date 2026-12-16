package main

import (
	"net/netip"
	"testing"
)

func TestSceneCheckChanges(t *testing.T) {
	prefixes := func(values ...string) []netip.Prefix {
		var out []netip.Prefix
		for _, v := range values {
			out = append(out, netip.MustParsePrefix(v))
		}
		return out
	}
	// Same number of addresses, with shared and disjoint parts in both scenes.
	selected := prefixes("10.1.0.0/24", "10.1.1.128/25")
	current := prefixes("10.1.0.0/25", "10.1.1.0/24")
	changes, err := compareScenePrefixes(selected, current)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, added, removed, addedTitle, removedTitle string }{
		{"", "10.1.0.128/25", "10.1.1.0/25", "新增 · 128 个地址", "移出 · 128 个地址"},
		{" 10.1.1.0/26 ", "无", "10.1.1.0/26", "新增 · 0 个地址", "移出 · 64 个地址"},
		{"10.1.0.255", "10.1.0.255/32", "无", "新增 · 1 个地址", "移出 · 0 个地址"},
		{"10.1.1.128", "无", "无", "新增 · 0 个地址", "移出 · 0 个地址"},
		{"10.1.0.0/23", "10.1.0.128/25", "10.1.1.0/25", "新增 · 128 个地址", "移出 · 128 个地址"},
	} {
		v := changes.view(tc.input)
		if v.added != tc.added || v.removed != tc.removed || v.addedTitle != tc.addedTitle || v.removedTitle != tc.removedTitle {
			t.Error(tc.input, v)
		}
	}
	for _, bad := range []string{"10.1.0.3/24", "10.0.0.0/7", "example.invalid", "203.0.113.1", "::ffff:10.1.1.1"} {
		v := changes.view(bad)
		if v.scope == "" || v != (sceneChangeView{scope: v.scope}) {
			t.Error("stale changes on invalid input", v)
		}
	}
	same, err := compareScenePrefixes(prefixes("10.1.0.0/24"), prefixes("10.1.0.128/25", "10.1.0.0/25"))
	if err != nil || len(same.added)+len(same.removed) != 0 {
		t.Fatal("different boundaries for identical set")
	}
	allRemoved, err := compareScenePrefixes(nil, privateRanges)
	if err != nil || allRemoved.view("").removedTitle != "移出 · 17891328 个地址" || allRemoved.view("").removed != prefixList(privateRanges) {
		t.Fatal("missing removals")
	}
}
