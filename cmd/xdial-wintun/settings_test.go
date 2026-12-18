package main

import (
	"crypto/sha256"
	"strings"
	"testing"
)

func TestSettingsPageBindings(t *testing.T) {
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for n, want := range []int{len(c.lines), len(c.groups), len(c.rules), len(c.scenes)} {
		page := settingsPage(n)
		rows := c.settingsRows(page)
		if want == 0 || len(rows) != want {
			t.Fatal(page, want, len(rows))
		}
		for i, r := range rows {
			if r.ordinal != i+1 || strings.Contains(r.label, ".invalid") || strings.Contains(r.label, "SENSITIVE") {
				t.Fatal("unsafe display or ordinal")
			}
			sel, ok := c.settingsSelection(page, r, false)
			if !ok || sel.edit || sel.primary == "" || sel.related == "" {
				t.Fatal("missing read-only route")
			}
			r.id = "stale"
			if _, ok := c.settingsSelection(page, r, true); ok {
				t.Fatal("accepted stale selection")
			}
		}
	}
	if _, ok := c.settingsSelection(settingsLines, memberChoice{}, true); ok {
		t.Fatal("empty selection")
	}
	active := filterNumberedRows(c.settingsRows(settingsScenes), "当前", nil, false)
	if len(active) != 1 || active[0].id != c.active {
		t.Fatal("active scene missing")
	}
}

func TestSettingsFilteredEdit(t *testing.T) {
	lib, c, want := duplicateVPNFixture(t)
	rows := filterNumberedRows(c.settingsRows(settingsLines), "Free VPN", nil, false)
	if len(rows) != 2 || !strings.Contains(rows[1].label, "来源 #3") {
		t.Fatal("missing duplicate source")
	}
	sel, ok := c.settingsSelection(settingsLines, rows[1], true)
	if !ok || !sel.edit || sel.row.id != want.id || sel.row.ordinal != want.ordinal {
		t.Fatal("wrong edit target")
	}
	l := c.lines[sel.row.ordinal-1]
	fields := l.vpnFields(sel.row.ordinal, c.lineUses[l.id])
	fields[0].Value = "Changed"
	e := catalogEdit{op: "vpn", id: l.id}
	if !l.readVPNFields(&e, fields) {
		t.Fatal("could not edit line")
	}
	next, err := projectLibrary(editTestApply(t, lib, e))
	if err != nil || next.line(l.id).name != "Changed" || next.line("free").name != "Free" {
		t.Fatal("wrong saved line")
	}
	for _, r := range c.settingsRows(settingsLines) {
		if s, ok := c.settingsSelection(settingsLines, r, true); !ok || (c.line(r.id).remote && s.edit) {
			t.Fatal("subscription editable")
		}
	}
}

func TestSettingsQuickVPN(t *testing.T) {
	lib, c, want := duplicateVPNFixture(t)
	rows := filterNumberedRows(c.settingsRows(settingsLines), "Free VPN", nil, false)
	if len(rows) != 2 || rows[1].id != want.id {
		t.Fatal("missing duplicates")
	}
	valid := true
	current := func() bool { return valid }
	reject := func(catalogEdit) { t.Fatal("unexpected write") }
	c.reviewSettingsQuick(settingsLines, rows[1], current, func(string) bool { return false }, reject)
	c.reviewSettingsQuick(settingsLines, rows[1], current, func(string) bool { valid = false; return true }, reject)
	valid = true
	for _, enable := range []bool{false, true} {
		calls := 0
		c.reviewSettingsQuick(settingsLines, rows[1], current, func(body string) bool {
			if !strings.Contains(body, "来源 #3") || !strings.Contains(body, "F3 #") || strings.Contains(body, ".invalid") {
				t.Fatal("bad confirmation")
			}
			return true
		}, func(e catalogEdit) {
			calls++
			if e.op != "vpnState" || e.id != want.id || e.enabled != enable {
				t.Fatal("wrong target")
			}
			lib = editTestApply(t, lib, e)
			editTestReject(t, lib, e)
		})
		var err error
		c, err = projectLibrary(lib)
		if err != nil || calls != 1 || c.line(want.id).enabled != enable || !c.line("free").enabled {
			t.Fatal("sibling changed")
		}
	}
}

func TestSettingsQuickProtect(t *testing.T) {
	lib := strings.Replace(editFixture, "\"name\":\"Free\"", "\"name\":\"Free\\u200b\"", 1)
	change := catalogEdit{op: "vpnState", id: "free", name: "unrelated", server: "other.invalid"}
	out := editTestApply(t, lib, change)
	editTestPreserved(t, out)
	l := editTestProfile(t, out).FindLine("free")
	if l.Enabled || l.Name != "Free\u200b" || l.VPNServer != "one.invalid" {
		t.Fatal("rewrote stored line data")
	}
	lib = strings.Replace(editFixture, "\"profiles\":[", "\"profiles\":["+editRemote+",", 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range c.settingsRows(settingsLines) {
		if c.settingsQuick(settingsLines, r, false).op != "" {
			t.Fatal("locked")
		}
		if r.id == "off" {
			continue
		}
		if c.settingsQuick(settingsLines, r, true).op != "" {
			t.Fatal("unsafe operation offered")
		}
		editTestReject(t, lib, catalogEdit{op: "vpnState", id: r.id})
	}
}

func TestSettingsQuickScene(t *testing.T) {
	c, err := projectLibrary(editFixture)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range c.settingsRows(settingsScenes) {
		calls := 0
		if c.settingsQuick(settingsScenes, r, false).op != "" {
			t.Fatal("online switch")
		}
		c.reviewSettingsQuick(settingsScenes, r, func() bool { return true }, func(body string) bool {
			if !strings.Contains(body, "关闭自动") || !strings.Contains(body, "单目标 VPN") || !strings.Contains(body, "F2 #") {
				t.Fatal("missing impact")
			}
			return true
		}, func(e catalogEdit) {
			calls++
			after, err := projectLibrary(editTestApply(t, editFixture, e))
			if err != nil || after.automatic || after.active != r.id || after.settingsQuick(settingsScenes, r, true).op != "" {
				t.Fatal("wrong selection", i)
			}
		})
		if calls != 1 {
			t.Fatal("missing selection")
		}
	}
}

func TestSettingsSceneLoginSelection(t *testing.T) {
	c, lib := sceneComparisonFixture(t, false)
	rows := c.settingsRows(settingsScenes)
	filtered := filterNumberedRows(rows, "#1", nil, false)
	if len(filtered) != 1 {
		t.Fatal("missing active row")
	}
	active := filtered[0]
	before := c.systemSelection(false)
	want, err := before.sceneScope(c, lib)
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.reviewSceneLogin(active, lib)
	if err != nil || r.selection != before || r.selection.temporary || r.count != len(want) || r.count == 0 || !strings.Contains(r.scene, "F2 #1") || !strings.Contains(r.line, "One") {
		t.Fatal("scene login differs from F1", err)
	}
	if c.sceneLoginSelection(active, true).server != "" {
		t.Fatal("sample can log in")
	}
	for _, row := range []memberChoice{{id: active.id, ordinal: 2}, {id: rows[1].id, ordinal: 1}, {}} {
		if got, err := c.reviewSceneLogin(row, lib); err != errChanged || got != (settingsLoginReview{}) {
			t.Fatal("wrong scene accepted")
		}
	}
	if _, err := c.reviewSceneLogin(active, lib+" "); err != errChanged {
		t.Fatal("stale library accepted")
	}
	if !c.automatic || c.systemSelection(false) != before {
		t.Fatal("mutated scene")
	}
	c.active = rows[1].id
	if _, err := c.reviewSceneLogin(rows[1], lib); err != errChanged {
		t.Fatal("active scenario mismatch")
	}
	c, lib = sceneComparisonFixture(t, true)
	if got, err := c.reviewSceneLogin(c.settingsRows(settingsScenes)[0], lib); err != errSceneUnsupported || got != (settingsLoginReview{}) {
		t.Fatal("unsupported scene widened")
	}
}

func lineReviewFixture() (catalog, string) {
	c := loginTestCatalog()
	const lib = "synthetic-line-snapshot"
	c.revision = sha256.Sum256([]byte(lib))
	return c, lib
}

func TestSettingsLineLoginReview(t *testing.T) {
	c, lib := lineReviewFixture()
	before := c.systemSelection(false)
	rows := c.settingsRows(settingsLines)
	filtered := filterNumberedRows(rows, "#30", nil, false)
	if len(filtered) != 1 {
		t.Fatal("line filter")
	}
	r, err := c.reviewLineLogin(filtered[0], lib)
	if err != nil || r.selection.line != "30" || !r.selection.temporary || !strings.Contains(r.line, "F3 #30") || !r.permits(r.selection, false) || r.permits(r.selection, true) {
		t.Fatal("invalid line review", err)
	}
	other := c.accountSelection(rows[3], false)
	if other.server != r.selection.server || r.permits(other, false) {
		t.Fatal("same gateway changed identity")
	}
	active, err := c.reviewLineLogin(rows[27], lib)
	if err != nil || active.selection != before || !active.permits(before, false) || active.permits(before, true) {
		t.Fatal("gateway review inferred scene scope")
	}
	for _, row := range []memberChoice{{id: "4", ordinal: 30}, rows[6], rows[16], rows[25], rows[4], {}} {
		if got, e := c.reviewLineLogin(row, lib); e != errChanged || got != (settingsLoginReview{}) {
			t.Fatal("unsafe line accepted", row.ordinal)
		}
	}
	if _, err := c.reviewLineLogin(filtered[0], lib+" "); err != errChanged {
		t.Fatal("stale library accepted")
	}
	if !c.automatic || c.systemSelection(false) != before {
		t.Fatal("changed default")
	}
	c, lib = sceneComparisonFixture(t, false)
	scene, err := c.reviewSceneLogin(c.settingsRows(settingsScenes)[0], lib)
	if err != nil || scene.permits(scene.selection, false) || !scene.permits(scene.selection, true) {
		t.Fatal("scene review widened")
	}
}

func TestSettingsOneSessionScene(t *testing.T) {
	c, lib := sceneComparisonFixture(t, false)
	before := c.systemSelection(false)
	rows := c.settingsRows(settingsScenes)
	row := filterNumberedRows(rows, "#2", nil, false)[0]
	r, err := c.reviewSceneLogin(row, lib)
	if err != nil || !r.once || !r.permits(r.selection, true) || r.permits(r.selection, false) || c.sceneLoginSelection(row, true).server != "" {
		t.Fatal("wrong session mode", err)
	}
	pair, err := r.checkedScene(c, row, lib)
	if err != nil || pair.changes == nil || pair.selected.program == nil || !strings.Contains(r.scene, "F2 #2") || !strings.Contains(r.line, "F3 #3") {
		t.Fatal("missing selected scene", err, r.scene, r.line)
	}
	server, scope, err := parseGateway(r.payload)
	if err != nil || server != "two.example.invalid" || len(scope) != r.count || prefixList(scope) != prefixList(pair.selected.program.prefixes) || prefixList(scope) == prefixList(pair.current.program.prefixes) {
		t.Fatal("wrong server or scene scope", err)
	}
	if !strings.Contains(r.selection.scopeReview(c, r.count), "仅本次") || !strings.Contains(r.selection.sessionLabel(c, r.count), "仅本次 · F2 #2 · F3 #3") {
		t.Fatal("unmarked temporary scene")
	}
	if _, err := r.selection.sceneScope(c, lib); err != errChanged {
		t.Fatal("ordinary F1 accepted inactive scene")
	}
	if _, err := r.selection.review(c, false); err != errChanged {
		t.Fatal("ordinary gateway accepted inactive scene")
	}
	if _, err := r.checkedScene(c, rows[0], lib); err != errChanged {
		t.Fatal("row changed")
	}
	if _, err := r.checkedScene(c, row, lib+" "); err != errChanged {
		t.Fatal("library changed")
	}
	for _, edit := range []func(*settingsLoginReview){
		func(s *settingsLoginReview) { s.ordinal = 1 }, func(s *settingsLoginReview) { s.once = false }, func(s *settingsLoginReview) { s.payload = strings.Replace(s.payload, "10.1.2.0/24", "10.1.3.0/24", 1) }, func(s *settingsLoginReview) { s.selection.line = before.line }, func(s *settingsLoginReview) { s.selection.server = before.server }, func(s *settingsLoginReview) { s.selection.temporary = true }, func(s *settingsLoginReview) { s.count = 0 },
	} {
		changed := r
		edit(&changed)
		if _, err := changed.checkedScene(c, row, lib); err != errChanged {
			t.Fatal("accepted changed review")
		}
	}
	if !c.automatic || c.systemSelection(false) != before || c.checkSnapshot(lib) != nil {
		t.Fatal("persisted temporary choice")
	}
	c.lines[0], c.lines[2] = c.lines[2], c.lines[0]
	if _, err := r.checkedScene(c, row, lib); err != errChanged {
		t.Fatal("F3 order changed")
	}
	c, lib = sceneComparisonFixture(t, true)
	if r, err = c.reviewSceneLogin(c.settingsRows(settingsScenes)[1], lib); err != nil || !r.once {
		t.Fatal("unrelated unsupported current scene prevented review", err)
	}
}

func TestSettingsLocateSceneVPN(t *testing.T) {
	c, lib := sceneComparisonFixture(t, false)
	before := c.systemSelection(false)
	c.lines[1].name, c.lines[2].name = "Same", "Same"
	all := c.settingsRows(settingsScenes)
	var search sceneSearch
	rows, _, _ := search.filter(c, all, "ip=10.1.2.3,172.16.0.1", func() (string, error) { return lib, nil })
	if len(rows) != 2 || rows[0].ordinal != 2 {
		t.Fatal("expected the full match first")
	}
	for i, row := range rows {
		line, ok := c.settingsSceneVPN(row)
		if !ok || line.ordinal != 3-i || line.id != c.scenes[row.ordinal-1].vpnID || strings.Contains(line.label, "invalid") {
			t.Fatal("wrong original line", line)
		}
		review, err := c.reviewSceneLogin(row, lib)
		if err != nil || review.selection.line != line.id {
			t.Fatal("located VPN differs from review", err)
		}
	}
	if !c.automatic || before != c.systemSelection(false) {
		t.Fatal("lookup changed scene")
	}
	for _, bad := range []memberChoice{{}, {id: all[0].id, ordinal: 2}, {id: all[1].id, ordinal: 3}} {
		if _, ok := c.settingsSceneVPN(bad); ok {
			t.Fatal("accepted stale scene")
		}
	}
	c.lines[2].enabled = false
	if line, ok := c.settingsSceneVPN(all[1]); !ok || line.ordinal != 3 || c.accountSelection(line, false).server != "" {
		t.Fatal("disabled VPN lookup changed login eligibility")
	}
	for _, bad := range []string{"", "direct", "missing"} {
		c.scenes[1].vpnID = bad
		if _, ok := c.settingsSceneVPN(all[1]); ok {
			t.Fatal("incorrect fallback")
		}
	}
}

func TestSettingsCompactRows(t *testing.T) {
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for i := range settingsPages {
		page := settingsPage(i)
		for _, row := range c.settingsRows(page) {
			v, ok := c.compactRow(page, row, true)
			if !ok || v.name == "" || v.detail == "" || strings.Contains(v.name+v.detail+v.state, ".invalid") || strings.Contains(v.name+v.detail+v.state, "SENSITIVE") {
				t.Fatalf("unsafe or incomplete card %d #%d", i, row.ordinal)
			}
			if page == settingsScenes && v.active != (row.id == c.active) {
				t.Fatal("wrong active scene")
			}
			if v.canToggle != (page == settingsLines && c.settingsQuick(page, row, true).op != "") {
				t.Fatal("unavailable switch")
			}
			if locked, _ := c.compactRow(page, row, false); locked.canToggle {
				t.Fatal("read-only switch")
			}
			row.id = "stale"
			if _, ok := c.compactRow(page, row, true); ok {
				t.Fatal("stale card")
			}
		}
	}
	for input, want := range map[string]string{"部分覆盖 · VPN 候选 1/2 · Name": "1/2 覆盖", "VPN 候选 1/1 · Name": "1/1 覆盖", "3 个候选网段 · Name": "3 个候选网段"} {
		v := settingsSummary{}
		v.sceneCoverage(input)
		if v.detail != want {
			t.Fatal(v.detail)
		}
	}
}
