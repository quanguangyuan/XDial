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
	for _, q := range []string{"ip=", "Ip=10.1.2.3/24", "ip=10.0.0.0/7", "目标=8.8.8.8", "ip=::ffff:10.1.2.3", "ip=host.invalid", "ip=10.1.2.3 ip=10.1.2.4"} {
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
