package main

import (
	"encoding/json"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

func TestSceneCheckBoundaries(t *testing.T) {
	p := scopedFixture()
	slices.Reverse(p.Scenarios[0].Bindings)
	data, _ := json.Marshal(p)
	lib, e := config.NewProfileLibrary(string(data))
	if e != nil {
		t.Fatal(e)
	}
	c, e := projectLibrary(lib)
	if e != nil {
		t.Fatal(e)
	}
	sel := c.systemSelection(false)
	program, e := sel.sceneProgram(c, lib)
	if e != nil {
		t.Fatal(e)
	}
	scope, e := sel.sceneScope(c, lib)
	if e != nil || !slices.Equal(program.prefixes, scope) {
		t.Fatal("preview differs from launch")
	}
	for input, want := range map[string][]string{
		"10.1.2.0/23":     {"VPN 候选 256 / 512", "直连 256"},
		"10.0.0.0/8":      {"VPN 候选 256 / 16777216", "直连 16776960"},
		"172.16.0.0/12":   {"VPN 候选 1048576 / 1048576", "直连 0"},
		"192.168.0.0/16":  {"VPN 候选 65536 / 65536", "直连 0"},
		"10.1.1.255":      {"F6 第 2 条", "F8 #1", "直连"},
		" 10.1.2.0 ":      {"F6 第 1 条", "F8 #2", "VPN 候选"},
		"10.1.2.255":      {"F6 第 1 条", "VPN 候选"},
		"10.1.3.0":        {"F6 第 2 条", "直连"},
		"172.16.0.0":      {"默认出口", "VPN 候选"},
		"192.168.255.255": {"默认出口", "VPN 候选"},
		"203.0.113.1":     {"不在候选"}, "::ffff:10.1.2.1": {"完整"}, "never.resolve.invalid": {"完整"}, "10.1.2.3/32": {"VPN 候选 1 / 1"}, "10.1.2.3:80": {"完整"},
	} {
		got := program.explain(input)
		for _, part := range want {
			if !strings.Contains(got, part) || strings.Contains(got, sel.server) {
				t.Fatal(input, got)
			}
		}
	}
	if _, e := sel.sceneProgram(c, lib+" "); e != errChanged {
		t.Fatal("stale library")
	}
	sel.temporary = true
	if _, e := sel.sceneProgram(c, lib); e != errChanged {
		t.Fatal("temporary line")
	}
}

func TestSceneCheckMergedRanges(t *testing.T) {
	p := scopedFixture()
	p.Scenarios[0].DefaultLineID = "direct"
	p.Scenarios[0].Bindings[0].LineID = "one"
	p.RuleSets[0].CIDRs = []string{"10.7.0.0/25"}
	p.RuleSets[1].CIDRs = []string{"10.7.0.128/25"}
	program, e := compileSceneProgram(p)
	if e != nil {
		t.Fatal(e)
	}
	if prefixList(program.prefixes) != "10.7.0.0/24" {
		t.Fatal("expected merged prefix")
	}
	for i := 0; i < 256; i++ {
		addr := netip.AddrFrom4([4]byte{10, 7, 0, byte(i)})
		win, ok := program.lookup(addr)
		if !ok || !win.vpn || win.mapping != 1+i/128 || win.rule != win.mapping {
			t.Fatal("lost original binding", i)
		}
	}
	if got := program.explain("10.7.1.1"); !strings.Contains(got, "默认出口") || !strings.Contains(got, "直连") {
		t.Fatal(got)
	}
	p.RuleSets[0].Invert = true
	program, e = compileSceneProgram(p)
	if e != nil {
		t.Fatal(e)
	}
	if got := program.explain("10.7.0.130"); !strings.Contains(got, "反向匹配") || !strings.Contains(got, "F6 第 1 条") {
		t.Fatal(got)
	}
	p = scopedFixture()
	p.RuleSets[0].CIDRs = []string{"0.0.0.0/0"}
	program, e = compileSceneProgram(p)
	if e != nil {
		t.Fatal(e)
	}
	if _, err := program.connectable(); err != errSceneEmpty || !strings.Contains(program.explain("10.0.0.1"), "直连") {
		t.Fatal("empty scope should be inspectable only")
	}
}

func sceneComparisonFixture(t *testing.T, unsupported bool) (catalog, string) {
	t.Helper()
	p := scopedFixture()
	p.Lines[0].Name = "One"
	p.Lines = append(p.Lines, config.Line{ID: "two", Name: "Two", Type: config.LineTypeVPN, Enabled: true, VPNServer: "two.example.invalid"})
	p.Scenarios[0].Name = "Same"
	p.Scenarios = append(p.Scenarios, config.Scenario{ID: "other", Name: "Same", DefaultLineID: "two", Bindings: []config.RuleBinding{{RuleSetID: "second", LineID: "two"}, {RuleSetID: "first", LineID: "direct"}}})
	if unsupported {
		p.Scenarios[0].Bindings = nil
	}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := config.NewProfileLibrary(string(data))
	if err != nil {
		t.Fatal(err)
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	c.automatic = true
	return c, lib
}

func TestSettingsSceneCheckFiltered(t *testing.T) {
	c, lib := sceneComparisonFixture(t, false)
	rows := c.settingsRows(settingsScenes)
	filtered := filterNumberedRows(rows, "#2", nil, false)
	if len(filtered) != 1 || filtered[0].ordinal != 2 || filtered[0].id == c.active {
		t.Fatal("wrong filtered scene")
	}
	before := c.systemSelection(false)
	pair, err := c.settingsSceneCheck(lib, filtered[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		preview             scenePreview
		scene, line, result string
	}{
		{pair.selected, "F2 #2", "Two", "VPN 候选"}, {pair.current, "F2 #1", "One", "直连"},
	} {
		if !strings.Contains(tc.preview.scene, tc.scene) || !strings.Contains(tc.preview.line, tc.line) || strings.Contains(tc.preview.line, "invalid") || !strings.Contains(tc.preview.program.explain("10.1.2.3"), tc.result) {
			t.Fatal("wrong scene, line or decision", tc.scene)
		}
	}
	if pair.changes == nil || pair.changes.view("").added != "10.1.2.0/24" || pair.changes.view("").removed != "无" {
		t.Fatal("expected an additional /24 in the inactive scene")
	}
	active, err := c.settingsSceneCheck(lib, rows[0])
	if err != nil || active.changes != nil || active.current.scene != "" || !slices.Equal(active.selected.program.prefixes, pair.current.program.prefixes) {
		t.Fatal("active scene compared to itself")
	}
	if c.systemSelection(false) != before || !c.automatic || c.checkSnapshot(lib) != nil || c.active != rows[0].id {
		t.Fatal("changed selection")
	}
	before.scene = filtered[0].id
	if _, err := before.sceneProgram(c, lib); err != errChanged {
		t.Fatal("F1 accepted inactive scene")
	}
}

func TestSettingsSceneCheckRefusesStale(t *testing.T) {
	c, lib := sceneComparisonFixture(t, true)
	rows := c.settingsRows(settingsScenes)
	pair, err := c.settingsSceneCheck(lib, rows[1])
	if err != nil || pair.selected.program == nil || pair.current.program != nil || pair.changes != nil || pair.comparisonIssue == "" {
		t.Fatal("unsupported current scene blocked preview", err)
	}
	if _, err := c.settingsSceneCheck(lib, rows[0]); err != errSceneUnsupported {
		t.Fatal("unsupported scene accepted", err)
	}
	for _, row := range []memberChoice{{id: rows[1].id, ordinal: 1}, {id: rows[0].id, ordinal: 2}, {id: rows[1].id, ordinal: 3}, {}} {
		if got, err := c.settingsSceneCheck(lib, row); err != errChanged || got != (sceneComparison{}) {
			t.Fatal("accepted invalid row")
		}
	}
	if got, err := c.settingsSceneCheck(lib+" ", rows[1]); err != errChanged || got != (sceneComparison{}) {
		t.Fatal("accepted stale snapshot")
	}
	for i := range c.lines {
		if c.lines[i].id == c.scenes[1].vpnID {
			c.lines[i].enabled = false
		}
	}
	if _, err := c.settingsSceneCheck(lib, rows[1]); err != errSceneUnsupported {
		t.Fatal("invalid line accepted")
	}
}

func TestSceneMappingReport(t *testing.T) {
	c, lib := sceneComparisonFixture(t, false)
	for i := range c.rules {
		c.rules[i].label = "Same"
	}
	row := c.settingsRows(settingsScenes)[1]
	pair, err := c.settingsSceneCheck(lib, row)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		input string
		parts []string
	}{
		{" 10.1.2.3 ", []string{"所选 · F2 #2", "F6 #1 → F3 #", "F8 #2 · Same", "当前 · F2 #1", "F6 #1 → 直连", "F8 #1 · Same", "引用 2 处"}},
		{"10.1.3.1", []string{"F6 #2 → 直连", "F8 #1 · Same"}},
	} {
		got, err := pair.mappingReport(c, lib, tc.input)
		if err != nil || strings.Contains(got, ".invalid") || strings.Contains(got, strings.TrimSpace(tc.input)) {
			t.Fatal(got, err)
		}
		for _, part := range tc.parts {
			if !strings.Contains(got, part) {
				t.Fatal(part, got)
			}
		}
	}
	for _, input := range []string{"", "invalid", "10.1.2.3/24", "10.1.2.3,", "172.16.0.1", "203.0.113.1"} {
		if pair.canInspectMappings(input) {
			t.Fatal("unexpected mapping", input)
		}
		if got, err := pair.mappingReport(c, lib, input); got != "" || err == nil {
			t.Fatal(input, got)
		}
	}
	if got, err := pair.mappingReport(c, lib+" ", "10.1.2.3"); got != "" || err != errChanged {
		t.Fatal("stale library")
	}
	stale := pair
	stale.revision[0] ^= 1
	if got, err := stale.mappingReport(c, lib, "10.1.2.3"); got != "" || err != errChanged {
		t.Fatal("stale comparison")
	}
	c.mappings[row.id].bindings[0].rule = c.rules[0].id
	if got, err := pair.mappingReport(c, lib, "10.1.2.3"); got != "" || err != errChanged {
		t.Fatal("rebound rule")
	}
}

func TestSceneMappingSummary(t *testing.T) {
	c, lib := sceneComparisonFixture(t, false)
	pair, err := c.settingsSceneCheck(lib, c.settingsRows(settingsScenes)[1])
	if err != nil {
		t.Fatal(err)
	}
	input := "10.1.2.0/23，10.1.2.3,10.1.2.0/24,172.16.0.1,172.16.0.1"
	got, err := pair.mappingReport(c, lib, input)
	if err != nil || !pair.canInspectMappings(input) || strings.Count(got, "共 513 个地址") != 2 || strings.Count(got, "默认出口 → F3 #") != 2 || strings.Contains(got, ".invalid") {
		t.Fatal(got, err)
	}
	parts := strings.Split(got, "当前 · ")
	if len(parts) != 2 || !strings.Contains(parts[0], "256 个地址 · F8 #2") || !strings.Contains(parts[0], "F6 #2 → 直连 · 256 个地址 · F8 #1") || !strings.Contains(parts[1], "F6 #1 → 直连 · 512 个地址") || strings.Contains(parts[1], "F6 #2") {
		t.Fatal(got)
	}
	simple, err := pair.mappingReport(c, lib, "172.16.0.1,10.1.2.0/23")
	if err != nil || simple != got {
		t.Fatal("query order or duplicates affected totals", simple, err)
	}
	defaults, err := pair.mappingReport(c, lib, "192.168.0.0/16")
	if err != nil || strings.Contains(defaults, "F6 #") || strings.Count(defaults, "默认出口 → F3 #") != 2 || strings.Count(defaults, "65536 个地址") != 4 {
		t.Fatal(defaults, err)
	}
	if got, err := pair.mappingReport(c, lib+" ", input); got != "" || err != errChanged {
		t.Fatal("stale summary")
	}
	for _, bad := range []string{"10.1.2.3/24", "10.1.2.3,invalid", strings.Repeat("10.1.2.3,", 16) + "10.1.2.3"} {
		if got, err := pair.mappingReport(c, lib, bad); got != "" || err == nil || pair.canInspectMappings(bad) {
			t.Fatal(bad, got)
		}
	}
}

func TestSceneMappingCountsKeepDistinctRules(t *testing.T) {
	p := scopedFixture()
	p.RuleSets[0].CIDRs = []string{"10.1.2.0/26", "10.1.2.192/26"}
	p.Scenarios[0].Bindings[0].LineID = "one"
	program, err := compileSceneProgram(p)
	if err != nil {
		t.Fatal(err)
	}
	q, _ := parseSceneTargets("10.1.2.0/23,10.1.2.255")
	counts, err := program.mappingCounts(q, 2)
	want := []mappingCount{{1, true, 128}, {2, true, 128}, {0, true, 256}}
	if err != nil || !slices.Equal(counts, want) || q.count(program.prefixes) != 512 {
		t.Fatal(counts, err)
	}
	p.RuleSets[0].Invert = true
	program, err = compileSceneProgram(p)
	if err != nil {
		t.Fatal(err)
	}
	counts, err = program.mappingCounts(q, 2)
	if err != nil || counts[0].count != 384 || counts[1].count != 128 || counts[2].count != 0 {
		t.Fatal(counts, err)
	}
}
