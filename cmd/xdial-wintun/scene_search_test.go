package main

import (
	"strings"
	"testing"
)

func TestSettingsSearchVPNTarget(t *testing.T) {
	c, lib := sceneComparisonFixture(t, false)
	before := c.systemSelection(false)
	all := c.settingsRows(settingsScenes)
	var search sceneSearch
	reads := 0
	read := func() (string, error) { reads++; return lib, nil }
	for _, q := range []string{"ip=", "Ip=10.1.2.3/24", "ip=10.0.0.0/7", "目标=8.8.8.8", "ip=::ffff:10.1.2.3", "ip=host.invalid", "ip=10.1.2.3 ip=host.invalid"} {
		if rows, input, hint := search.filter(c, all, q, read); len(rows) != 0 || input != "" || hint == "" {
			t.Fatal(q, rows, input, hint)
		}
	}
	if rows, input, _ := search.filter(c, all, "#2 Same", read); len(rows) != 1 || rows[0] != all[1] || input != "" || reads != 0 {
		t.Fatal("ordinary search read the library")
	}
	for _, tc := range []struct {
		query, target, coverage string
		matches                 int
	}{
		{"ip=10.1.2.3", "10.1.2.3", "1/1", 1},
		{"目标=10.1.2.0/23 #2 Same", "10.1.2.0/23", "256/512", 1},
		{"#2 IP=10.1.2.128/25", "10.1.2.128/25", "128/128", 1},
		{"ip=172.16.0.0/12", "172.16.0.0/12", "1048576/1048576", 2},
		{"ip=10.1.3.0/24", "10.1.3.0/24", "", 0},
		{"#1 ip=10.1.2.3", "10.1.2.3", "", 0},
	} {
		rows, input, hint := search.filter(c, all, tc.query, read)
		if len(rows) != tc.matches || input != tc.target || hint == "" {
			t.Fatal(tc, rows, input, hint)
		}
		for _, r := range rows {
			if r.id != all[r.ordinal-1].id || !strings.Contains(r.label, "VPN 候选 "+tc.coverage) || !strings.Contains(r.label, "VPN F3 #") || strings.Contains(r.label, "invalid") {
				t.Fatal(r)
			}
			review, err := c.reviewSceneLogin(r, lib)
			if err != nil || review.ordinal != r.ordinal || review.once != (r.id != c.active) || (len(rows) == 1 && r.ordinal != 2) {
				t.Fatal("wrong login", err)
			}
			if _, err = review.checkedScene(c, r, lib+" "); err != errChanged {
				t.Fatal("accepted stale review")
			}
		}
	}
	if reads != 1 || c.systemSelection(false) != before || !c.automatic || strings.Contains(all[1].label, "候选") {
		t.Fatal("unexpected search side effects")
	}
	c.revision[0] ^= 1
	if rows, _, hint := search.filter(c, all, "ip=10.1.2.3", read); len(rows) != 0 || hint == "" || reads != 2 {
		t.Fatal("old revision reused")
	}
	c, lib = sceneComparisonFixture(t, true)
	rows, _, _ := search.filter(c, c.settingsRows(settingsScenes), "ip=10.1.2.3", read)
	if len(rows) != 1 || rows[0].ordinal != 2 || reads != 3 {
		t.Fatal("unsupported current scene blocked another scene")
	}
}

func TestSettingsFindScenesByVPN(t *testing.T) {
	c, lib := sceneComparisonFixture(t, false)
	before := c.systemSelection(false)
	all := c.settingsRows(settingsScenes)
	allLines := c.settingsRows(settingsLines)
	if _, ok := c.sceneLine(allLines[0]); ok || allLines[0].id != "direct" {
		t.Fatal("direct offered for VPN lookup")
	}
	lines := allLines[1:]
	reads := 0
	read := func() (string, error) { reads++; return lib, nil }
	var search sceneSearch
	for i, line := range lines {
		line.label = "Same"
		pin, ok := c.sceneLine(line)
		if !ok {
			t.Fatal("valid VPN rejected")
		}
		search.line = pin
		for _, query := range []string{"", "Same", "目标=172.16.0.0/12"} {
			rows, _, hint := search.filter(c, all, query, read)
			if len(rows) != 1 || rows[0].ordinal != i+1 || hint == "" || search.line != pin {
				t.Fatal("wrong candidate", query, rows)
			}
			review, err := c.reviewSceneLogin(rows[0], lib)
			if err != nil || review.selection.line != line.id || review.once != (i != 0) {
				t.Fatal("wrong gateway", err)
			}
		}
		rows, _, _ := search.filter(c, all, "#2 ip=10.1.2.0/23", read)
		if len(rows) != i || (i == 1 && !strings.Contains(rows[0].label, "256/512")) {
			t.Fatal("line restriction lost", rows)
		}
	}
	if reads != 1 || before != c.systemSelection(false) || !c.automatic {
		t.Fatal("unexpected read or selection change")
	}
	search.line = sceneLineFilter{}
	if rows, _, _ := search.filter(c, all, "ip=172.16.0.1", read); len(rows) != 2 {
		t.Fatal("did not restore both scenes")
	}
	search.line, _ = c.sceneLine(lines[1])
	for _, bad := range []memberChoice{{}, {id: lines[1].id, ordinal: 1}, {id: lines[0].id, ordinal: 3}} {
		if _, ok := c.sceneLine(bad); ok {
			t.Fatal("accepted stale row")
		}
	}
	c.lines[2].enabled = false
	if rows, _, hint := search.filter(c, all, "", read); len(rows) != 0 || hint == "" {
		t.Fatal("disabled line retained")
	}
	c.lines[2].enabled = true
	c.revision[0] ^= 1
	if rows, _, hint := search.filter(c, all, "ip=172.16.0.1", read); len(rows) != 0 || hint == "" || reads != 1 {
		t.Fatal("stale filter rebound")
	}
	c, lib = sceneComparisonFixture(t, true)
	search.line, _ = c.sceneLine(c.settingsRows(settingsLines)[1])
	if rows, _, hint := search.filter(c, c.settingsRows(settingsScenes), "", read); len(rows) != 0 || hint == "" {
		t.Fatal("unsupported scene offered")
	}
}

func TestSettingsMultipleSceneTargets(t *testing.T) {
	c, lib := sceneComparisonFixture(t, false)
	all := c.settingsRows(settingsScenes)
	before := c.systemSelection(false)
	var search sceneSearch
	reads := 0
	read := func() (string, error) { reads++; return lib, nil }
	for _, query := range []string{"覆盖=全部", "ip=10.1.2.3,", "ip=10.1.2.3,,172.16.0.1", "ip=10.1.2.3,172.16.0.1/24", "ip=10.1.2.3 目标=192.0.2.1", "ip=" + strings.Repeat("10.1.2.3,", maxSceneTargets) + "10.1.2.4"} {
		if rows, input, hint := search.filter(c, all, query, read); len(rows) != 0 || input != "" || hint == "" || reads != 0 {
			t.Fatal("invalid search", query, rows, hint)
		}
	}
	const targets = "10.1.2.0/24,172.16.0.1,10.1.2.3"
	for _, q := range []string{"Same ip=" + targets, "IP=10.1.2.0/24 目标=172.16.0.1 ip=10.1.2.3"} {
		rows, input, hint := search.filter(c, all, q, read)
		if input != targets || len(rows) != 2 || rows[0].ordinal != 2 || rows[1].ordinal != 1 || hint != "全部覆盖 1 · 部分覆盖 1" || !strings.HasPrefix(rows[0].label, "全部覆盖 · VPN 候选 257/257") || !strings.HasPrefix(rows[1].label, "部分覆盖 · VPN 候选 1/257") {
			t.Fatal(rows, input, hint)
		}
		review, err := c.reviewSceneLogin(rows[0], lib)
		original, e := c.reviewSceneLogin(all[1], lib)
		if err != nil || e != nil || review != original || !review.once {
			t.Fatal("filter changed scene scope")
		}
	}
	rows, _, _ := search.filter(c, all, "#2 目标=10.1.2.3，172.16.0.1 覆盖=全部", read)
	if len(rows) != 1 || rows[0].ordinal != 2 {
		t.Fatal("full coverage filter", rows)
	}
	search.line, _ = c.sceneLine(c.settingsRows(settingsLines)[1])
	if rows, _, _ := search.filter(c, all, "ip="+targets+" 覆盖=全部", read); len(rows) != 0 {
		t.Fatal("partial scene escaped filter")
	}
	if rows, _, _ := search.filter(c, all, "ip="+targets, read); len(rows) != 1 || rows[0].ordinal != 1 {
		t.Fatal("line lost")
	}
	if before != c.systemSelection(false) || !c.automatic || reads != 1 {
		t.Fatal("changed saved scene or reread library")
	}
}

func TestSceneCheckMultipleTargets(t *testing.T) {
	c, lib := sceneComparisonFixture(t, false)
	pair, err := c.settingsSceneCheck(lib, c.settingsRows(settingsScenes)[1])
	if err != nil {
		t.Fatal(err)
	}
	ranges, err := pair.selected.program.ranges()
	if err != nil {
		t.Fatal(err)
	}
	const input = "10.1.2.0/25,10.1.2.128/25,10.1.2.3，10.1.3.1,172.16.0.1"
	v := ranges.view(input)
	if v.vpn != "10.1.2.0/24\r\n172.16.0.1/32" || v.direct != "10.1.3.1/32" || v.vpnTitle != "VPN 候选 · 257 个地址" || v.directTitle != "直连 · 1 个地址" {
		t.Fatal(v)
	}
	if d := pair.changes.view(input); d.added != "10.1.2.0/24" || d.removed != "无" {
		t.Fatal(d)
	}
	if !strings.Contains(pair.current.program.explain(input), "1 / 258") || !strings.Contains(pair.selected.program.explain(input), "257 / 258") {
		t.Fatal("summary mismatch")
	}
	if bad := input + ",invalid"; ranges.view(bad) != (sceneRangeView{}) || pair.changes.view(bad).added != "" || !strings.Contains(pair.selected.program.explain(bad), "第 6 项") {
		t.Fatal("stale preview")
	}
}
