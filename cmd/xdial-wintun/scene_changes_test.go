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

func TestSceneCheckSelectedRanges(t *testing.T) {
	c, lib := sceneComparisonFixture(t, false)
	pair, err := c.settingsSceneCheck(lib, c.settingsRows(settingsScenes)[1])
	if err != nil {
		t.Fatal(err)
	}
	p := pair.selected.program
	before := prefixList(p.prefixes)
	ranges, err := p.ranges()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, vpn, direct, vpnTitle, directTitle string }{
		{"10.1.2.0/23", "10.1.2.0/24", "10.1.3.0/24", "VPN 候选 · 256 个地址", "直连 · 256 个地址"},
		{" 10.1.2.128/25 ", "10.1.2.128/25", "无", "VPN 候选 · 128 个地址", "直连 · 0 个地址"},
		{"10.1.2.255", "10.1.2.255/32", "无", "VPN 候选 · 1 个地址", "直连 · 0 个地址"},
		{"10.1.3.0/32", "无", "10.1.3.0/32", "VPN 候选 · 0 个地址", "直连 · 1 个地址"},
		{"10.1.0.0/22", "10.1.2.0/24", "10.1.0.0/23\r\n10.1.3.0/24", "VPN 候选 · 256 个地址", "直连 · 768 个地址"},
	} {
		got := ranges.view(tc.input)
		if got.vpn != tc.vpn || got.direct != tc.direct || got.vpnTitle != tc.vpnTitle || got.directTitle != tc.directTitle {
			t.Error(tc.input, got)
		}
	}
	for _, bad := range []string{"10.1.2.1/24", "10.0.0.0/7", "::ffff:10.1.2.3", "203.0.113.7", "invalid.test"} {
		if ranges.view(bad) != (sceneRangeView{}) {
			t.Error("stale result", bad)
		}
	}
	if ranges.view("").vpn != before || prefixList(p.prefixes) != before {
		t.Fatal("query changed candidate scope")
	}
	for _, block := range privateRanges {
		if countInPrefix(block, ranges.vpn)+countInPrefix(block, ranges.direct) != prefixSize(block) {
			t.Fatal("incomplete partition")
		}
	}
	for _, prefix := range ranges.vpn {
		if countInPrefix(prefix, ranges.direct) != 0 {
			t.Fatal("overlap")
		}
	}
	for _, allVPN := range []bool{false, true} {
		p := new(sceneProgram)
		if allVPN {
			p.prefixes = privateRanges
		}
		r, err := p.ranges()
		if err != nil {
			t.Fatal(err)
		}
		v := r.view(" ")
		full, empty := v.direct, v.vpn
		if allVPN {
			full, empty = v.vpn, v.direct
		}
		if full != prefixList(privateRanges) || empty != "无" {
			t.Fatal(v)
		}
	}
}

func TestSceneCheckLineChange(t *testing.T) {
	c := catalog{lines: []lineRow{{id: "one", name: "Same"}, {id: "unused"}, {id: "two", name: "Same"}}, scenes: []sceneRow{{id: "a", vpnID: "one"}, {id: "b", vpnID: "two"}}}
	a := scenePreview{id: "a", program: &sceneProgram{prefixes: []netip.Prefix{netip.MustParsePrefix("10.1.0.0/25"), netip.MustParsePrefix("10.1.1.0/24")}}}
	b := scenePreview{id: "b", program: &sceneProgram{prefixes: []netip.Prefix{netip.MustParsePrefix("10.1.0.0/24"), netip.MustParsePrefix("10.1.1.128/25")}}}
	diff, err := c.compareSceneVPN(b, a)
	if err != nil {
		t.Fatal(err)
	}
	v := diff.view("")
	if v.direction != "F3 #1 → F3 #3" || v.switchedTitle != "换线 · 256 个地址" || v.switched != "10.1.0.0/25\r\n10.1.1.128/25" || v.added != "10.1.0.128/25" || v.removed != "10.1.1.0/25" {
		t.Fatal(v)
	}
	reverse, err := c.compareSceneVPN(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if r := reverse.view(""); r.direction != "F3 #3 → F3 #1" || r.switched != v.switched || r.added != v.removed || r.removed != v.added {
		t.Fatal(r)
	}
	if r := diff.view("10.1.0.0/26，10.1.0.1,10.1.1.255"); r.switchedTitle != "换线 · 65 个地址" || r.switched != "10.1.0.0/26\r\n10.1.1.255/32" || r.direction != v.direction {
		t.Fatal(r)
	}
	if r := diff.view("10.1.1.0/25"); r.switched != "无" || r.direction != "" {
		t.Fatal(r)
	}
	if r := diff.view("10.1.0.0/26,bad"); r.scope == "" || r != (sceneChangeView{scope: r.scope}) {
		t.Fatal(r)
	}
	b.program = a.program
	equal, err := c.compareSceneVPN(b, a)
	if err != nil || equal.view("").switchedTitle != "换线 · 384 个地址" || len(equal.added)+len(equal.removed) != 0 {
		t.Fatal("identical VPN coverage lost change", err)
	}
	c.scenes[1].vpnID = "one"
	same, err := c.compareSceneVPN(b, a)
	if err != nil || same.view("").switched != "无" || same.direction != "" {
		t.Fatal("same VPN flagged", err)
	}
	c.scenes[1].vpnID = "unknown"
	if _, err := c.compareSceneVPN(b, a); err != errChanged {
		t.Fatal("missing line", err)
	}
}

func TestSceneCheckCompiledLineChange(t *testing.T) {
	c, lib := sceneComparisonFixture(t, false)
	before := c.systemSelection(false)
	pair, err := c.settingsSceneCheck(lib, c.settingsRows(settingsScenes)[1])
	if err != nil {
		t.Fatal(err)
	}
	v := pair.changes.view("10.1.2.3,172.16.0.1,192.168.0.0/24")
	if v.switchedTitle != "换线 · 257 个地址" || v.direction == "" || v.added != "10.1.2.3/32" || v.removed != "无" {
		t.Fatal(v)
	}
	if pair.changes.view("").switchedTitle != "换线 · 1114112 个地址" || c.systemSelection(false) != before || !c.automatic || c.checkSnapshot(lib) != nil {
		t.Fatal("unexpected shared VPN scope or selection")
	}
}
