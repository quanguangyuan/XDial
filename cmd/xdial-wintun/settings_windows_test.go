package main

import (
	"github.com/kafeifei/xdial/core/config"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Instantiate the real dialog and its child controls with no WS_VISIBLE,
// no installed tray, no saved profile and no synthetic mouse or keyboard events.
func TestSettingsHiddenWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	old, prev := tray, settingsWindow
	defer func() { tray, settingsWindow = old, prev }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	tray.catalog, tray.phase, tray.options, tray.quitting = c, trayIdle, trayOptions{}, false
	s := &settingsDialog{}
	settingsWindow = s
	template := settingsTemplate()
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance); err != nil {
		t.Fatal(err)
	}
	h, _, err := user32.NewProc("CreateDialogIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&template[0])), 0, settingsCallback, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer func() {
		user32.NewProc("DestroyWindow").Call(h)
		if s.headingFont != 0 {
			gdi.NewProc("DeleteObject").Call(s.headingFont)
		}
	}()
	if v, _, _ := user32.NewProc("IsWindowVisible").Call(h); v != 0 || dialogOwner() != h || s.send(prefsNav, 0x18b, 0, 0) != 4 {
		t.Fatal("wrong settings window")
	}
	for i := range settingsPages {
		s.page = settingsPage(i)
		s.refresh()
		if len(s.cards) != len(s.rows) {
			t.Fatal("missing card", i)
		}
		for _, id := range s.actionIDs() {
			if label, ok := formText(s.ctrl(id)); !ok || label == "" {
				t.Fatal("missing action", i, id)
			}
		}
		if s.send(prefsRows, 0x18b, 0, 0) != len(c.settingsRows(s.page)) {
			t.Fatal("native row count", i)
		}
	}
	checkGeneralPages(t, s)
	checkLineCards(t, s)
	checkSceneCards(t, s)
	s.page = settingsLines
	s.refresh()
	s.label(prefsSearch, "Free VPN")
	if sel, ok := s.selection(); !ok || !sel.edit || sel.row.id != "free" || len(s.rows) != 1 {
		t.Fatal("filter or editor binding")
	}
	if text, ok := formText(s.ctrl(prefsQuick)); !ok || text != "停用线路" {
		t.Fatal("missing line status action")
	}
	if v, _, _ := user32.NewProc("IsWindowEnabled").Call(s.ctrl(prefsConnect)); v != 0 {
		t.Fatal("sample login enabled")
	}
	tray.phase = trayOnline
	if _, ok := s.selection(); ok {
		t.Fatal("accepted stale phase")
	}
	s.refresh()
	if sel, ok := s.selection(); !ok || sel.edit {
		t.Fatal("online editing")
	}
	if v, _, _ := user32.NewProc("IsWindowEnabled").Call(s.ctrl(prefsAdd)); v != 0 {
		t.Fatal("online create enabled")
	}
	if v, _, _ := user32.NewProc("IsWindowEnabled").Call(s.ctrl(prefsQuick)); v != 0 {
		t.Fatal("online toggle enabled")
	}
	tray.options.dir = "changed"
	if _, ok := s.selection(); ok {
		t.Fatal("accepted stale library")
	}
	tray.catalog = loginTestCatalog()
	tray.phase = trayIdle
	tray.previewLocked = false
	s.queries[settingsLines] = "#30"
	s.refresh()
	if sel, ok := s.selection(); !ok || sel.row.id != "30" {
		t.Fatal("filtered line lost")
	}
	if v, _, _ := user32.NewProc("IsWindowEnabled").Call(s.ctrl(prefsConnect)); v == 0 {
		t.Fatal("login disabled")
	}
	tray.phase = trayOnline
	s.refresh()
	if v, _, _ := user32.NewProc("IsWindowEnabled").Call(s.ctrl(prefsConnect)); v != 0 {
		t.Fatal("online login enabled")
	}
	checkHiddenSettingsScene(t, s, instance)
	checkHiddenSceneLogin(t, s, instance)
	checkHiddenLineLogin(t, s, instance)
	checkHiddenFindScenes(t, s)
}

// A 线路 card expands into one list item per field plus a footer, hosts
// native controls only while open, and a new line starts as a draft card.
func checkLineCards(t *testing.T, s *settingsDialog) {
	t.Helper()
	// Cards read their fields from the library, as the real window does.
	// In preview mode that library is tray.sample.
	lib := routeFixture(t)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	sample, catalog := tray.sample, tray.catalog
	defer func() { tray.sample, tray.catalog = sample, catalog }()
	tray.sample, tray.catalog = lib, c
	s.page = settingsLines
	s.refresh()
	if !s.lc.detailOK || len(s.lc.details) == 0 {
		t.Fatal("line details were not reloaded after an unreadable library")
	}
	count := func() int { return s.send(prefsRows, 0x18b, 0, 0) }
	base := count()
	if base != len(s.rows) || len(s.lc.hwnds) != 0 {
		t.Fatal("collapsed cards", base, len(s.rows))
	}
	key := ""
	for _, row := range s.rows {
		if v, ok := tray.catalog.lineCard(row, true, ""); ok && v.expandable {
			key = row.id
			break
		}
	}
	if key == "" {
		t.Fatal("no expandable line in the fixture")
	}
	s.toggleCard(key)
	s.refresh()
	if s.lc.expanded != key || count() != base+len(s.lc.fields)+1 || len(s.lc.fields) == 0 {
		t.Fatal("expanded card items", count(), len(s.lc.fields))
	}
	s.toggleCard(key)
	s.refresh()
	if s.lc.expanded != "" || count() != base || len(s.lc.hwnds) != 0 {
		t.Fatal("collapsed again", count())
	}
	s.lc.serial++
	s.lc.drafts = append(s.lc.drafts, lineDraftCard{serial: s.lc.serial, kind: config.LineTypeTrojan, fields: lineCardFields(lineDraft(config.LineTypeTrojan), false)})
	s.lc.expanded = draftKey(s.lc.serial)
	s.refresh()
	if count() != base+1+len(s.lc.fields)+1 || s.lc.items[base].draft != 0 {
		t.Fatal("draft card", count())
	}
	s.trashLineCard(s.lc.items[base])
	s.refresh()
	if count() != base || len(s.lc.drafts) != 0 {
		t.Fatal("draft discarded", count())
	}
	s.lc.detailOK = false
}

// A 场景 card expands in place into one list item per row, hosts the name
// and 添加 SSID fields only while open, and saves each edit at once.
func checkSceneCards(t *testing.T, s *settingsDialog) {
	t.Helper()
	lib := routeFixture(t)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	sample, catalog := tray.sample, tray.catalog
	defer func() { tray.sample, tray.catalog, s.sc.expanded = sample, catalog, "" }()
	tray.sample, tray.catalog = lib, c
	s.page = settingsScenes
	s.refresh()
	count := func() int { return s.send(prefsRows, 0x18b, 0, 0) }
	base := count()
	if base != len(s.rows) || s.sc.hwnds[0] != 0 || !s.sc.matchOK || len(s.sc.heads) != base {
		t.Fatal("collapsed scene cards", base, len(s.rows))
	}
	if title, _ := formText(s.ctrl(formSave)); title != "展开" {
		t.Fatal("primary action", title)
	}
	// Scene B has one Wi-Fi name and one binding.
	s.run(formSave) // the selected row is the current scene A
	if s.sc.expanded != "a" {
		t.Fatal("打开 did not expand the card in place")
	}
	s.toggleSceneCard("b")
	s.refresh()
	expanded := base - 1 + len(sceneItems(1, 0, 1, 1))
	if s.sc.expanded != "b" || count() != expanded || s.sc.hwnds[0] == 0 || s.sc.hwnds[1] == 0 {
		t.Fatal("expanded scene card", count(), expanded)
	}
	if name, _ := formText(s.sc.hwnds[0]); name != "B" {
		t.Fatal("name field", name)
	}
	user32.NewProc("SetWindowTextW").Call(s.sc.hwnds[0], uintptr(unsafe.Pointer(wide("Office"))))
	if !s.commitSceneName() || tray.catalog.scene("b").name != "Office" || s.sc.expanded != "b" {
		t.Fatal("rename")
	}
	s.addSceneSSID("Lab")
	s.refresh()
	if count() != expanded+1 || len(s.sc.match.ssids["b"]) != 2 {
		t.Fatal("added Wi-Fi name", count())
	}
	s.addSceneSSID("Lab")
	if s.sc.err != "" {
		t.Fatal("a repeated name is a no-op", s.sc.err)
	}
	s.copySceneCard("b")
	s.refresh()
	if len(tray.catalog.scenes) != 3 || s.sc.expanded == "b" || tray.catalog.scene(s.sc.expanded).name != "Office 副本" {
		t.Fatal("copy", s.sc.expanded)
	}
	s.toggleSceneCard(s.sc.expanded)
	s.refresh()
	if count() != base+1 || s.sc.hwnds[0] != 0 {
		t.Fatal("collapsed again", count())
	}
	s.page = settingsLines
	s.refresh()
	if s.sc.items != nil || s.sc.shown {
		t.Fatal("scene cards kept on another page")
	}
}

// The four 通用 pages replace the list with their rows and hide the list
// controls; choosing a 配置 page brings the list back.
func checkGeneralPages(t *testing.T, s *settingsDialog) {
	t.Helper()
	// The test dialog is never shown, so read each control's own style.
	shown := func(id uintptr) bool {
		style, _, _ := user32.NewProc("GetWindowLongPtrW").Call(s.ctrl(id), ^uintptr(15)) // GWL_STYLE
		return style&0x10000000 != 0
	}
	for _, b := range generalButtons {
		s.run(uintptr(b.id))
		want := generalRows(b.page, generalSnapshot())
		if s.general != b.page || len(s.cards) != len(want) || len(s.generalRows) != len(want) || len(s.gs.heights) != len(want) || s.send(prefsRows, 0x18b, 0, 0) != 0 {
			t.Fatal("general page rows", b.page)
		}
		if heading, _ := formText(s.ctrl(prefsHeading)); heading != generalTitles[b.page] {
			t.Fatal("general heading", heading)
		}
		if s.send(prefsNav, 0x188, 0, 0) != -1 || shown(prefsAdd) || shown(prefsSearch) || shown(prefsActions) {
			t.Fatal("list controls on a general page")
		}
	}
	s.send(prefsNav, 0x186, uintptr(settingsRules), 0)
	settingsProc(s.hwnd, 0x111, uintptr(prefsNav)|1<<16, s.ctrl(prefsNav))
	if s.general != generalNone || s.page != settingsRules || !shown(prefsAdd) || !shown(prefsSearch) {
		t.Fatal("list page not restored")
	}
}

func checkHiddenSettingsScene(t *testing.T, s *settingsDialog, instance windows.Handle) {
	t.Helper()
	c, lib := sceneComparisonFixture(t, false)
	tray.catalog, tray.phase = c, trayOnline
	dir, sample := tray.options.dir, tray.sample
	tray.options.dir, tray.sample = "", lib
	defer func() { tray.options.dir, tray.sample = dir, sample }()
	s.page = settingsScenes
	s.refresh()
	s.label(prefsSearch, "ip=10.1.2.3/24")
	if _, ok := s.selection(); ok || s.sceneTarget != "" {
		t.Fatal("invalid target retained row")
	}
	s.label(prefsSearch, "ip=10.1.2.3")
	sel, ok := s.selection()
	if !ok || sel.edit || sel.row.ordinal != 2 || len(s.rows) != 1 {
		t.Fatal("scene selection lost")
	}
	if v, _, _ := user32.NewProc("IsWindowEnabled").Call(s.ctrl(prefsSceneCheck)); v == 0 {
		t.Fatal("read-only check disabled")
	}
	pair, err := c.settingsSceneCheck(lib, sel.row)
	if err != nil {
		t.Fatal(err)
	}
	s.check = &sceneCheckDialog{sceneComparison: pair, settings: true, initialTarget: s.sceneTarget}
	s.busy = true
	defer func() { s.check = nil; s.busy = false }()
	tpl := s.check.template()
	h, _, e := user32.NewProc("CreateDialogIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&tpl[0])), s.hwnd, sceneCheckCallback, 0)
	if h == 0 {
		t.Fatal(e)
	}
	ui := settingsDialog{hwnd: h}
	if input, ok := formText(ui.ctrl(loginTarget)); !ok || input != "10.1.2.3" {
		t.Fatal("missing target")
	}
	if v, ok := formText(ui.ctrl(prefsAddedRanges)); !ok || v != "10.1.2.3/32" {
		t.Fatal("missing comparison")
	}

	if owner, _, _ := user32.NewProc("GetWindow").Call(h, 4); owner != s.hwnd || s.check.hwnd != h || ui.ctrl(loginPassword) != 0 || ui.ctrl(formSave) != 0 {
		t.Fatal("wrong child or login controls")
	}
	for _, id := range []uintptr{prefsAddedRanges, prefsRemovedRanges, prefsSwitchedRanges, loginPrefixes, prefsDirectRanges, prefsBindingReport} {
		style, _, _ := user32.NewProc("GetWindowLongW").Call(ui.ctrl(id), ^uintptr(15))
		if style&0x800 == 0 {
			t.Fatal("editable comparison", id)
		}
	}
	enabled := func() bool {
		v, _, _ := user32.NewProc("IsWindowEnabled").Call(ui.ctrl(prefsInspectMapping))
		return v != 0
	}
	if !enabled() {
		t.Fatal("missing mapping action")
	}
	s.check.inspectMapping(&ui)
	if got, ok := formText(ui.ctrl(prefsBindingReport)); !ok || !strings.Contains(got, "F8 #2") || !strings.Contains(got, "F8 #1") {
		t.Fatal("missing binding report", got)
	}
	tray.sample += " "
	s.check.inspectMapping(&ui)
	if got, ok := formText(ui.ctrl(prefsBindingReport)); !ok || got != errChanged.Error() {
		t.Fatal("accepted stale library", got)
	}
	tray.sample = lib
	for _, input := range []string{"10.1.2.3/32", "10.1.2.3,10.1.3.1", "10.1.2.0/23,10.1.2.3"} {
		ui.label(loginTarget, input)
		if label, ok := formText(ui.ctrl(prefsInspectMapping)); !ok || label != "按映射统计" || !enabled() {
			t.Fatal("missing summary action", label)
		}
		if got, _ := formText(ui.ctrl(prefsBindingReport)); got != "" {
			t.Fatal("retained prior results")
		}
		s.check.inspectMapping(&ui)
		want, err := pair.mappingReport(c, lib, input)
		if got, ok := formText(ui.ctrl(prefsBindingReport)); err != nil || !ok || got != want || got == "" {
			t.Fatal("wrong mapping counts", got, err)
		}
	}
	for _, input := range []string{"172.16.0.1", "10.1.2.3/24", "10.1.2.3,invalid", "invalid"} {
		ui.label(loginTarget, input)
		if got, ok := formText(ui.ctrl(prefsBindingReport)); !ok || got != "" || enabled() {
			t.Fatal("stale binding", input, got)
		}
	}
	for _, tc := range []struct{ input, title, list, arrow string }{
		{"172.16.0.1,172.16.0.0/24,10.1.2.3", "换线 · 256 个地址", "172.16.0.0/24", pair.changes.direction},
		{"10.1.2.3", "换线 · 0 个地址", "无", ""},
		{"192.168.0.1", "换线 · 1 个地址", "192.168.0.1/32", pair.changes.direction},
		{"192.168.0.1/24", "", "", ""},
	} {
		ui.label(loginTarget, tc.input)
		for id, want := range map[uintptr]string{prefsSwitchedTitle: tc.title, prefsSwitchedRanges: tc.list, prefsSwitchDirection: tc.arrow} {
			if got, ok := formText(ui.ctrl(id)); !ok || got != want {
				t.Fatal("wrong switched range", tc.input, id, got)
			}
		}
	}
	for _, tc := range []struct{ input, title, list string }{
		{"", "新增 · 256 个地址", "10.1.2.0/24"},
		{"10.1.2.128/25", "新增 · 128 个地址", "10.1.2.128/25"},
		{"10.1.2.3/24", "", ""},
		{"", "新增 · 256 个地址", "10.1.2.0/24"},
		{"10.1.2.3", "新增 · 1 个地址", "10.1.2.3/32"},
	} {
		ui.label(loginTarget, tc.input)
		for id, want := range map[uintptr]string{prefsAddedTitle: tc.title, prefsAddedRanges: tc.list} {
			if v, ok := formText(ui.ctrl(id)); !ok || v != want {
				t.Fatal("wrong change view", tc.input, id, v)
			}
		}
	}
	for id, want := range map[uintptr]string{prefsRemovedRanges: "无", loginTargetResult: pair.selected.program.explain("10.1.2.3"), prefsCurrentResult: pair.current.program.explain("10.1.2.3"), loginPrefixes: "10.1.2.3/32", prefsDirectRanges: "无", formCancel: "返回设置"} {
		if v, ok := formText(ui.ctrl(id)); !ok || v != want {
			t.Fatal("wrong scene comparison", id, v)
		}
	}
	ui.label(loginTarget, "10.1.2.3,10.1.3.1,172.16.0.1")
	for id, want := range map[uintptr]string{loginPrefixes: "10.1.2.3/32\r\n172.16.0.1/32", prefsDirectRanges: "10.1.3.1/32", prefsAddedRanges: "10.1.2.3/32", prefsRemovedRanges: "无"} {
		if got, ok := formText(ui.ctrl(id)); !ok || got != want {
			t.Fatal("wrong multiple targets", id, got)
		}
	}
	ui.label(loginTarget, "10.1.2.0/23")
	for id, want := range map[uintptr]string{loginTargetResult: "VPN 候选 256 / 512", prefsCurrentResult: "VPN 候选 0 / 512", loginPrefixes: "10.1.2.0/24", prefsDirectRanges: "10.1.3.0/24", prefsVPNTitle: "VPN 候选 · 256 个地址", prefsDirectTitle: "直连 · 256 个地址"} {
		if v, ok := formText(ui.ctrl(id)); !ok || !strings.Contains(v, want) {
			t.Fatal("wrong CIDR comparison", id, v)
		}
	}
	user32.NewProc("DestroyWindow").Call(h)
	s.refresh()
	if s.check.hwnd != 0 || s.queries[settingsScenes] != "ip=10.1.2.3" || s.selected[settingsScenes] != sel.row.id || tray.catalog.active != c.active || !tray.catalog.automatic || tray.phase != trayOnline {
		t.Fatal("preview changed settings or session")
	}
	s.busy = false
	s.label(prefsSearch, "#2")
	if s.sceneTarget != "" {
		t.Fatal("retained target")
	}
}

func checkHiddenSceneLogin(t *testing.T, s *settingsDialog, instance windows.Handle) {
	t.Helper()
	oldBuild, oldLogin := trayBuild, loginWindow
	defer func() { trayBuild, loginWindow = oldBuild, oldLogin }()
	trayBuild = "1"
	c, lib := sceneComparisonFixture(t, false)
	tray.catalog, tray.phase = c, trayIdle
	s.page = settingsScenes
	s.refresh()
	enabled := func() bool { v, _, _ := user32.NewProc("IsWindowEnabled").Call(s.ctrl(prefsSceneLogin)); return v != 0 }
	if title, ok := formText(s.ctrl(prefsSceneLogin)); !ok || title != "仅本次连接…" || !enabled() {
		t.Fatal("missing one-session action", title)
	}
	s.label(prefsSearch, "#1")
	sel, ok := s.selection()
	if !ok || !enabled() {
		t.Fatal("filtered current scene unavailable")
	}
	tray.phase = trayOnline
	s.refresh()
	if enabled() {
		t.Fatal("online scene login")
	}
	tray.phase = trayIdle
	tray.previewLocked = true
	s.refresh()
	if enabled() {
		t.Fatal("offline preview login")
	}
	tray.previewLocked = false
	s.refresh()
	r, err := c.reviewSceneLogin(sel.row, lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"#1", "#2"} {
		s.label(prefsSearch, query)
		sel, ok := s.selection()
		if !ok || !enabled() {
			t.Fatal("missing scene selection")
		}
		r, err = c.reviewSceneLogin(sel.row, lib)
		if err != nil || r.once != (query == "#2") {
			t.Fatal("wrong scene mode", err)
		}
		d := r.dialog()
		loginWindow = &d
		if s.canOpenSettingsLogin(sel) {
			t.Fatal("nested account allowed")
		}
		tpl := d.template()
		h, _, e := user32.NewProc("CreateDialogIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&tpl[0])), s.hwnd, loginCallback, 0)
		if h == 0 {
			t.Fatal(e)
		}
		ui := settingsDialog{hwnd: h}
		owner, _, _ := user32.NewProc("GetWindow").Call(h, 4)
		style, _, _ := user32.NewProc("GetWindowLongW").Call(ui.ctrl(loginServer), ^uintptr(15))
		if v, ok := formText(ui.ctrl(loginServer)); !ok || v != r.selection.server || style&0x800 == 0 || owner != s.hwnd || ui.ctrl(loginSceneVPN) == 0 || ui.ctrl(loginSceneCheck) == 0 {
			t.Fatal("wrong gateway, controls or owner")
		}
		if title, ok := formText(ui.ctrl(loginHeading)); !ok || strings.Contains(title, "仅本次") != r.once {
			t.Fatal("wrong heading", title)
		}
		load := func() (string, error) { return lib, nil }
		plan, e := d.prepareSystem(true, load)
		if e != nil || plan.payload != r.payload || plan.selected != r.selection || strings.Contains(plan.label, "仅本次") != r.once {
			t.Fatal("wrong scene launch", e)
		}
		if _, err := d.prepareSystem(true, func() (string, error) { return lib + " ", nil }); err != errChanged {
			t.Fatal("accepted stale library")
		}
		if _, err := d.prepareSystem(false, load); err != errChanged {
			t.Fatal("gateway fallback allowed")
		}
		for _, id := range []uintptr{loginUser, loginPassword, loginLine, loginSystem, formSave} {
			if ui.ctrl(id) != 0 {
				t.Fatal("unexpected login control", id)
			}
		}
		loginProc(h, 0x111, formSave, 0)
		loginProc(h, 0x111, loginSystem, 0)
		if d.child != nil || d.pending != nil || d.verify != nil || d.finished || d.closing {
			t.Fatal("unexpected login or worker")
		}
		user32.NewProc("DestroyWindow").Call(h)
		if d.font != 0 {
			gdi.NewProc("DeleteObject").Call(d.font)
		}
		loginWindow = nil
		s.refresh()
		if !enabled() || s.queries[settingsScenes] != query || s.selected[settingsScenes] != sel.row.id || !tray.catalog.automatic {
			t.Fatal("lost scene on return")
		}
	}
}

func checkHiddenLineLogin(t *testing.T, s *settingsDialog, instance windows.Handle) {
	t.Helper()
	oldBuild, oldLogin := trayBuild, loginWindow
	defer func() { trayBuild, loginWindow = oldBuild, oldLogin }()
	trayBuild = "1"
	c, lib := lineReviewFixture()
	tray.catalog, tray.phase = c, trayIdle
	s.page = settingsLines
	s.queries[s.page] = "#30"
	s.refresh()
	enabled := func(id uintptr) bool { v, _, _ := user32.NewProc("IsWindowEnabled").Call(s.ctrl(id)); return v != 0 }
	sel, ok := s.selection()
	if !ok || sel.row.ordinal != 30 || !enabled(prefsLineLogin) || !enabled(prefsConnect) || enabled(prefsSceneLogin) {
		t.Fatal("wrong line actions")
	}
	tray.previewLocked = true
	s.refresh()
	if enabled(prefsLineLogin) {
		t.Fatal("preview line login")
	}
	tray.previewLocked = false
	tray.phase = trayOnline
	s.refresh()
	if enabled(prefsLineLogin) {
		t.Fatal("online line login")
	}
	tray.phase = trayIdle
	s.refresh()
	for _, i := range []int{29, 27} {
		r, err := c.reviewLineLogin(c.settingsRows(settingsLines)[i], lib)
		if err != nil {
			t.Fatal(err)
		}
		d := r.dialog()
		loginWindow = &d
		if s.canOpenSettingsLogin(sel) || !r.allowsCommand(loginSystem) || r.allowsCommand(loginSceneVPN) || r.allowsCommand(formSave) {
			t.Fatal("unsafe command set")
		}
		tpl := d.template()
		h, _, e := user32.NewProc("CreateDialogIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&tpl[0])), s.hwnd, loginCallback, 0)
		if h == 0 {
			t.Fatal(e)
		}
		ui := settingsDialog{hwnd: h}
		style, _, _ := user32.NewProc("GetWindowLongW").Call(ui.ctrl(loginServer), ^uintptr(15))
		if v, ok := formText(ui.ctrl(loginServer)); !ok || v != r.selection.server || style&0x800 == 0 || ui.ctrl(loginSystem) == 0 {
			t.Fatal("incorrect gateway review")
		}
		if text, ok := formText(ui.ctrl(loginTraffic)); !ok || text != r.line {
			t.Fatal("wrong original number")
		}
		if text, ok := formText(ui.ctrl(loginStatus)); !ok || !strings.Contains(text, "不应用场景规则") {
			t.Fatal("missing scope warning")
		}
		for _, id := range []uintptr{loginUser, loginPassword, loginSceneCheck, loginSceneVPN, formSave, loginLine} {
			if ui.ctrl(id) != 0 {
				t.Fatal("unexpected line control", id)
			}
			loginProc(h, 0x111, id, 0)
		}
		if d.pending != nil || d.child != nil || d.verify != nil || d.finished || d.closing {
			t.Fatal("unexpected attempt")
		}
		user32.NewProc("DestroyWindow").Call(h)
		if d.font != 0 {
			gdi.NewProc("DeleteObject").Call(d.font)
		}
		loginWindow = nil
	}
	s.refresh()
	if s.selected[settingsLines] != "30" || !tray.catalog.automatic || tray.catalog.active != c.active {
		t.Fatal("settings changed")
	}
}

func checkHiddenFindScenes(t *testing.T, s *settingsDialog) {
	t.Helper()
	c, lib := sceneComparisonFixture(t, false)
	tray.catalog, tray.phase, tray.options.dir, tray.sample = c, trayOnline, "", lib
	s.page = settingsLines
	s.queries[settingsLines] = "#3"
	s.queries[settingsScenes] = "ip=172.16.0.1,10.1.2.3"
	s.busy = true
	defer func() { s.busy = false }()
	s.refresh()
	if v, _, _ := user32.NewProc("IsWindowEnabled").Call(s.ctrl(prefsFindScenes)); v == 0 {
		t.Fatal("read-only line lookup disabled")
	}
	s.findLineScenes()
	if s.page != settingsScenes || s.send(prefsNav, 0x188, 0, 0) != int(settingsScenes) || s.sceneTarget != "172.16.0.1,10.1.2.3" || len(s.rows) != 1 || s.rows[0].ordinal != 2 {
		t.Fatal("line lookup lost target or identity")
	}
	for id, want := range map[uintptr]string{prefsHeading: "场景 · F3 #3", prefsFindScenes: "全部线路", prefsSearch: "ip=172.16.0.1,10.1.2.3"} {
		if v, ok := formText(s.ctrl(id)); !ok || v != want {
			t.Fatal(id, v)
		}
	}
	// The existing line filter hides the scene's VPN. A round trip must
	// restore that filter as well as the selected scene and line restriction.
	s.queries[settingsLines], s.selected[settingsLines] = "#2", "one"
	if title, _ := formText(s.ctrl(prefsLocateVPN)); title != "定位 F3 #3" {
		t.Fatal(title)
	}
	s.locateSceneVPN()
	if sel, ok := s.selection(); !ok || s.page != settingsLines || sel.row.id != "two" || sel.row.ordinal != 3 || sel.edit || len(s.rows) != 1 || s.visit == nil {
		t.Fatal("wrong read-only line visit")
	}
	for id, want := range map[uintptr]string{prefsSearch: "#3", prefsLocateVPN: "返回 F2 #2"} {
		if got, _ := formText(s.ctrl(id)); got != want {
			t.Fatal("wrong lookup control", id, got)
		}
	}
	s.locateSceneVPN()
	if sel, ok := s.selection(); !ok || s.page != settingsScenes || sel.row.ordinal != 2 || s.search.line.id != "two" || s.sceneTarget != "172.16.0.1,10.1.2.3" || s.queries[settingsLines] != "#2" || s.selected[settingsLines] != "one" || s.visit != nil {
		t.Fatal("lost filters after line visit")
	}
	s.queries[settingsLines], s.selected[settingsLines] = "#3", "two"
	s.queries[settingsScenes] = "ip=10.1.3.1"
	s.refresh()
	if len(s.rows) != 0 {
		t.Fatal("unmatched target kept a row")
	}
	s.findLineScenes()
	if s.search.line.id != "" || s.sceneTarget != "10.1.3.1" || s.queries[settingsLines] != "#3" || tray.catalog.active != c.active || !tray.catalog.automatic || tray.phase != trayOnline {
		t.Fatal("unexpected state after removing line restriction")
	}
	s.locateSceneVPN()
	if s.page != settingsScenes || s.visit != nil {
		t.Fatal("visited an empty result")
	}
	s.queries[settingsScenes] = "#2"
	s.queries[settingsLines] = "#2"
	s.refresh()
	s.locateSceneVPN()
	tray.catalog.revision[0] ^= 1
	s.refresh()
	if s.visit != nil || s.queries[settingsLines] != "#2" || len(s.rows) != 1 || s.rows[0].id != "one" {
		t.Fatal("stale visit survived configuration change")
	}

}
