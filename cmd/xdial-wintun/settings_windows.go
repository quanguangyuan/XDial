package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	prefsNav = 401 + iota
	prefsHeading
	prefsSearch
	prefsClear
	prefsRows
	prefsCount
	prefsAdd
	prefsRelated
	prefsMore
	prefsLibrary
	prefsSources
	prefsAutomatic
	prefsPlan
	prefsMappings
	prefsStatus
	prefsQuick
	prefsConnect
	prefsSceneCheck
	prefsCurrentResult
	prefsSceneLogin
	prefsLineLogin
	prefsChangeScope
	prefsAddedTitle
	prefsAddedRanges
	prefsRemovedTitle
	prefsRemovedRanges
	prefsSwitchedTitle
	prefsSwitchedRanges
	prefsSwitchDirection
	prefsFindScenes
	prefsVPNTitle
	prefsDirectTitle
	prefsDirectRanges
	prefsGeneral
	prefsLocateVPN
	prefsInspectMapping
	prefsBindingReport
	prefsActions
	prefsConfig
	prefsStartup
	prefsAppearance
	prefsSystem
	prefsAbout
	prefsProfile
	prefsManage
	prefsLatencyList
	prefsLatencyOne
)

// The 通用 sidebar buttons, in the Mac order.
var generalButtons = [...]struct {
	id   uint16
	page generalPage
}{{prefsStartup, generalStartup}, {prefsAppearance, generalAppearance}, {prefsSystem, generalSystem}, {prefsAbout, generalAbout}}

func generalButtonPage(id uintptr) generalPage {
	for _, b := range generalButtons {
		if uintptr(b.id) == id {
			return b.page
		}
	}
	return generalNone
}

func settingsTemplate() []uint16 {
	const tab = 0x10000
	const list = tab | 0x151 // LBS_NOTIFY | LBS_NOINTEGRALHEIGHT
	d := newDialogTemplate("XDial 设置", 480, 264)
	d.item(0x82, prefsConfig, 0x80, 12, 12, 80, 11, "配置")
	d.item(0x83, prefsNav, list, 8, 27, 87, 78, "")
	d.item(0x82, prefsGeneral, 0x80, 12, 113, 80, 11, "通用")

	for i, b := range generalButtons {
		d.item(0x80, b.id, tab|11, 8, uint16(128+i*18), 87, 16, generalTitles[b.page])
	}
	d.item(0x82, prefsHeading, 0x80, 118, 11, 104, 20, "")
	// One line, right-aligned beside the picker; SS_ENDELLIPSIS keeps a long
	// translation from wrapping into the heading.
	d.item(0x82, prefsStatus, 0x4082, 226, 15, 116, 12, "")
	// The Mac toolbar: the configuration picker and 管理配置.
	d.item(0x80, prefsProfile, tab|11, 346, 10, 96, 16, "配置")
	d.item(0x80, prefsManage, tab|11, 446, 10, 21, 16, "管理配置")
	d.item(0x81, prefsSearch, tab|0x80, 136, 38, 310, 11, "")
	d.item(0x80, prefsClear, tab|11, 447, 37, 15, 13, "清除")
	// The Mac 测当前列表 beside the search on 线路 and 线路组; placed by
	// placeLatencyButton, hidden elsewhere.
	d.item(0x80, prefsLatencyList, tab|11, 0, 0, 0, 0, "测当前列表")
	// Variable item heights let a 线路 card span several items. The
	// expanded card's controls are children of the list, which clips them.
	d.item(0x83, prefsRows, tab|0x161|0x200000|0x02000000, 116, 58, 352, 168, "")
	d.item(0x82, prefsCount, 0x4080, 118, 236, 174, 13, "")
	d.item(0x80, prefsActions, tab|11, 296, 234, 21, 16, "更多操作")
	d.item(0x80, formSave, tab|11, 322, 234, 60, 16, "打开")
	d.item(0x80, prefsAdd, tab|11, 388, 234, 79, 16, "")
	// Keep command labels and enabled states available to the native menu.
	for _, cmd := range []struct {
		id    uint16
		label string
	}{
		{prefsLocateVPN, "定位 VPN 线路"}, {prefsFindScenes, "查找场景"},
		{prefsLineLogin, "按线路连接…"}, {prefsSceneLogin, "按场景连接…"},
		{prefsConnect, "线路账号…"}, {prefsSceneCheck, "检查网段…"},
		{prefsQuick, ""}, {prefsMore, ""}, {prefsRelated, ""},
		{prefsLatencyOne, "测速所选线路"},
		{prefsMappings, "场景规则映射…"}, {prefsAutomatic, "Wi-Fi 自动切换…"}, {prefsPlan, "分流预览…"},
	} {
		d.item(0x80, cmd.id, 0, 0, 0, 0, 0, cmd.label)
	}
	return d.template()
}

// Only the tray UI thread owns this dialog. Nested editors belong to it so
// a modal prompt cannot fall behind the settings window or the hidden tray.
var settingsWindow *settingsDialog
var settingsCallback = windows.NewCallback(settingsProc)

type settingsDialog struct {
	hwnd, headingFont    uintptr
	searchShift          int32 // the search box gives this width to 测当前列表
	page                 settingsPage
	hoverRow, pressedRow int // one-based, zero when idle
	rows                 []memberChoice
	cards                []settingsSummary
	queries, selected    [len(settingsPages)]string
	revision             [32]byte
	dir                  string
	phase                trayPhase
	busy                 bool
	check                *sceneCheckDialog
	search               sceneSearch
	sceneTarget          string
	visit                *settingsLineVisit
	general              generalPage // a 通用 page replaces the list page
	generalRows          []generalRow
	gs                   smoothScroll // pixel scrolling of the 通用 page
	genFocus             int          // keyboard row on the 通用 page
	genShown             generalPage  // page the scroll position belongs to
	placed               int          // 1 list layout, 2 general layout
	dpi                  uintptr
	lc                   lineCardsPage  // 线路 cards
	sc                   sceneCardsPage // 场景 cards
}

// A temporary F3 lookup must not overwrite the user's normal line search.
type settingsLineVisit struct {
	query, selected string
	sceneOrdinal    int
}

func (s *settingsDialog) restoreLineSearch() {
	if s.visit == nil {
		return
	}
	s.queries[settingsLines], s.selected[settingsLines] = s.visit.query, s.visit.selected
	s.visit = nil
}

func dialogOwner() uintptr {
	if settingsWindow != nil && settingsWindow.hwnd != 0 {
		return settingsWindow.hwnd
	}
	return tray.hwnd
}

// settingsStartGeneral opens the next settings window on a 通用 page.
var settingsStartGeneral generalPage

func showSettings() {
	if settingsWindow != nil || tray.menu || tray.quitting || formDraft != nil {
		return
	}
	template := settingsTemplate()
	var instance windows.Handle
	if len(template) == 0 || windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance) != nil {
		return
	}
	s := &settingsDialog{}
	settingsWindow = s
	wasVisible := visible()
	if wasVisible {
		hideTray()
	}
	result, _, _ := user32.NewProc("DialogBoxIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&template[0])), tray.hwnd, settingsCallback, 0)
	settingsWindow = nil
	if s.headingFont != 0 {
		gdi.NewProc("DeleteObject").Call(s.headingFont)
	}
	if tray.quitting {
		exitTray()
		return
	}
	if wasVisible {
		showTray()
	}
	if result == ^uintptr(0) {
		message("XDial 设置", "无法打开设置窗口。", 0x30)
	}
}

func (s *settingsDialog) ctrl(id uintptr) uintptr {
	h, _, _ := user32.NewProc("GetDlgItem").Call(s.hwnd, id)
	return h
}
func (s *settingsDialog) send(id, msg, w, l uintptr) int {
	r, _, _ := user32.NewProc("SendDlgItemMessageW").Call(s.hwnd, id, msg, w, l)
	return int(int32(r))
}
func (s *settingsDialog) addString(id uintptr, text string) int {
	r, _, _ := user32.NewProc("SendDlgItemMessageW").Call(s.hwnd, id, 0x180, 0, uintptr(unsafe.Pointer(wide(text))))
	return int(int32(r))
}
func (s *settingsDialog) label(id uintptr, text string) {
	text = captionText(s.ctrl(id), text)
	user32.NewProc("SetDlgItemTextW").Call(s.hwnd, id, uintptr(unsafe.Pointer(wide(text))))
}
func (s *settingsDialog) enable(id uintptr, on bool) {
	var v uintptr
	if on {
		v = 1
	}
	user32.NewProc("EnableWindow").Call(s.ctrl(id), v)
}
func (s *settingsDialog) init() bool {
	dpi, _, _ := user32.NewProc("GetDpiForWindow").Call(s.hwnd)
	if dpi == 0 {
		dpi = 96
	}
	s.dpi, s.lc.focus = dpi, -1
	s.headingFont, _, _ = gdi.NewProc("CreateFontW").Call(uintptr(-int(22*dpi/96)), 0, 0, 0, 650, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Microsoft YaHei UI"))))
	if s.headingFont != 0 {
		s.send(prefsHeading, 0x30, s.headingFont, 1)
	}
	for i, p := range settingsPages {
		if s.addString(prefsNav, "   "+p.title) != i {
			return false
		}
	}
	for _, id := range []uintptr{prefsRelated, prefsQuick, prefsConnect, prefsLineLogin, prefsSceneLogin, prefsSceneCheck, prefsMore, prefsLocateVPN, prefsFindScenes, prefsMappings, prefsAutomatic, prefsPlan} {
		user32.NewProc("ShowWindow").Call(s.ctrl(id), 0)
	}
	s.send(prefsNav, 0x1a0, 0, 35*dpi/96) // LB_SETITEMHEIGHT
	lineListControls.NewProc("SetWindowSubclass").Call(s.ctrl(prefsSearch), searchCallback, 1, 0)
	lineListControls.NewProc("SetWindowSubclass").Call(s.ctrl(prefsRows), lineListCallback, 1, 0)
	s.send(prefsNav, 0x186, 0, 0)
	if p := settingsStartGeneral; p != generalNone {
		settingsStartGeneral = generalNone
		s.openGeneral(p)
	} else {
		s.refresh()
	}
	return true
}

func (s *settingsDialog) current() bool {
	return !tray.quitting && s.revision == tray.catalog.revision && s.dir == tray.options.dir && s.phase == tray.phase
}
func (s *settingsDialog) selection() (settingsSelection, bool) {
	i := s.rowIndex(s.send(prefsRows, 0x188, 0, 0)) // LB_GETCURSEL
	if !s.current() || i < 0 || i >= len(s.rows) {
		return settingsSelection{}, false
	}
	return tray.catalog.settingsSelection(s.page, s.rows[i], tray.canEdit())
}
func (s *settingsDialog) buttons() {
	sel, ok := s.selection()
	if ok {
		s.selected[s.page] = sel.row.id
	} else {
		sel.primary, sel.related = "打开", "查看关联"
	}
	if v, open := s.selectedLineCard(); ok && open && v.expandable {
		sel.primary = "展开"
		if s.lc.expanded == sel.row.id {
			sel.primary = "收起"
		}
	}
	if ok && s.scenesShown() {
		sel.primary = "展开"
		if s.sc.expanded == sel.row.id {
			sel.primary = "收起"
		}
	}
	s.label(formSave, sel.primary)
	s.label(prefsRelated, sel.related)
	s.enable(formSave, ok)
	s.enable(prefsRelated, ok)
	if s.page == settingsScenes {
		line, found := tray.catalog.settingsSceneVPN(sel.row)
		label := "定位 VPN 线路"
		if found {
			label = tr(fmt.Sprintf("定位 F3 #%d", line.ordinal), fmt.Sprintf("Locate F3 #%d", line.ordinal))
		}
		s.label(prefsLocateVPN, label)
		s.enable(prefsLocateVPN, ok && found)
	} else if s.page == settingsLines && s.visit != nil {
		s.label(prefsLocateVPN, tr(fmt.Sprintf("返回 F2 #%d", s.visit.sceneOrdinal), fmt.Sprintf("Back to F2 #%d", s.visit.sceneOrdinal)))
		s.enable(prefsLocateVPN, true)
	}

	if s.page == settingsLines {
		s.label(prefsFindScenes, "查找场景")
		_, usable := tray.catalog.sceneLine(sel.row)
		s.enable(prefsFindScenes, ok && usable)
	} else if s.page == settingsScenes && s.search.line.id != "" {
		s.label(prefsFindScenes, "全部线路")
		s.enable(prefsFindScenes, true)
	}
	s.latencyButtons(sel.row, ok)
	s.enable(prefsSceneCheck, ok && s.page == settingsScenes)
	canLogin := ok && s.canOpenSettingsLogin(sel)
	if ok && sel.page == settingsScenes && sel.row.id != tray.catalog.active {
		s.label(prefsSceneLogin, "仅本次连接…")
	} else {
		s.label(prefsSceneLogin, "按场景连接…")
	}
	s.enable(prefsSceneLogin, canLogin && sel.page == settingsScenes)
	s.enable(prefsLineLogin, canLogin && sel.page == settingsLines)
	s.enable(prefsConnect, ok && s.page == settingsLines && tray.canStart() && tray.catalog.accountSelection(sel.row, previewOnly() || tray.previewLocked).server != "")
	quick := liveQuick(tray.catalog.settingsQuick(sel.page, sel.row, tray.canEdit()), tray.trayView)
	if quick.label == "" {
		quick.label = "无可用操作"
	}
	s.label(prefsQuick, quick.label)
	s.enable(prefsQuick, ok && quick.op != "")
}
func (s *settingsDialog) refresh() {
	if s.visit != nil && (s.dir != tray.options.dir || s.revision != tray.catalog.revision) {
		if s.dir != tray.options.dir {
			s.visit = nil
			s.queries[settingsLines], s.selected[settingsLines] = "", ""
		} else {
			s.restoreLineSearch()
		}
		s.label(prefsSearch, s.queries[s.page])
	}
	if s.dir != tray.options.dir {
		s.search = sceneSearch{}
	} else if s.revision != tray.catalog.revision {
		s.search.ranges = nil
	}
	s.revision, s.dir, s.phase = tray.catalog.revision, tray.options.dir, tray.phase
	s.label(prefsProfile, tray.catalog.editorName())
	s.enable(prefsProfile, tray.canStart() && !tray.previewLocked && !previewOnly())
	s.enable(prefsManage, tray.canStart() && !tray.previewLocked && !previewOnly())
	for _, b := range generalButtons {
		s.enable(uintptr(b.id), true)
		user32.NewProc("InvalidateRect").Call(s.ctrl(uintptr(b.id)), 0, 0)
	}
	if !s.linesShown() {
		s.dropLineCards()
	}
	if !s.scenesShown() {
		s.dropSceneCards()
	}
	s.layoutPage()
	if s.general != generalNone {
		s.refreshGeneral()
		return
	}
	p := settingsPages[s.page]
	title := p.title
	if s.page == settingsScenes && s.search.line.id != "" {
		title = fmt.Sprintf("场景 · F3 #%d", s.search.line.ordinal)
	}
	s.label(prefsHeading, title)
	mode := ""
	if previewOnly() {
		mode = "离线示例 · 退出后丢弃"
	}
	if !tray.canStart() {
		if mode != "" {
			mode += " · "
		}
		mode += liveSettingsNote()
	}
	s.label(prefsStatus, mode)
	s.enable(prefsAutomatic, tray.canStart())
	s.label(prefsMore, p.more)
	s.label(prefsAdd, p.add)
	s.enable(prefsAdd, tray.canEdit() && (s.page != settingsLines || !tray.previewLocked))
	user32.NewProc("InvalidateRect").Call(s.ctrl(prefsSearch), 0, 1)
	clearState := uintptr(0)
	if s.queries[s.page] != "" {
		clearState = 5
	}
	user32.NewProc("ShowWindow").Call(s.ctrl(prefsClear), clearState)
	all := tray.catalog.settingsRows(s.page)
	var rows []memberChoice
	var hint string
	s.sceneTarget = ""
	if s.page == settingsScenes {
		rows, s.sceneTarget, hint = s.search.filter(tray.catalog, all, s.queries[s.page], currentLibrary)
	} else {
		rows = filterNumberedRows(all, s.queries[s.page], nil, false)
	}
	s.send(prefsRows, 0xb, 0, 0) // WM_SETREDRAW
	// At most one of the card pages was shown; the other was dropped above.
	top, wasShown := s.send(prefsRows, 0x18e, 0, 0), s.lc.shown || s.sc.shown
	s.send(prefsRows, 0x184, 0, 0) // LB_RESETCONTENT
	index := 0
	if s.page == settingsLines {
		s.rows = rows
		if index = s.fillLineItems(rows); s.lc.items == nil {
			rows = nil
		}
	} else if s.page == settingsScenes {
		s.rows = rows
		if index = s.fillSceneItems(rows); s.sc.items == nil {
			rows = nil
		}
	} else {
		for i, row := range rows {
			title := fmt.Sprintf("  %d.   %s", row.ordinal, row.label)
			if s.addString(prefsRows, title) != i {
				s.send(prefsRows, 0x184, 0, 0)
				rows = nil
				break
			}
			if row.id == s.selected[s.page] {
				index = i
			}
		}
	}
	s.hoverRow, s.pressedRow = 0, 0
	s.rows = rows
	s.cards = make([]settingsSummary, len(rows))
	names := make(map[string]int, len(rows))
	for i, row := range rows {
		v, ok := tray.catalog.compactRow(s.page, row, tray.canEdit())
		if !ok {
			continue
		}
		if s.page == settingsScenes && (s.sceneTarget != "" || s.search.line.id != "") {
			v.sceneCoverage(row.label)
		}
		s.cards[i] = v
		names[v.name]++
	}
	for i, v := range s.cards {
		if names[v.name] > 1 {
			s.cards[i].name = fmt.Sprintf("#%d  %s", rows[i].ordinal, v.name)
		}
	}
	if s.page == settingsLines {
		s.buildLineCards(rows)
	}
	if s.page == settingsScenes {
		s.buildSceneHeads(rows)
	}
	if len(rows) > 0 {
		s.send(prefsRows, 0x186, uintptr(index), 0)
	}
	if s.page == settingsLines {
		s.lc.shown = true
		s.settleLineItems(top, wasShown)
	}
	if s.page == settingsScenes {
		s.sc.shown = true
		s.settleSceneItems(top, wasShown)
	}
	s.send(prefsRows, 0xb, 1, 0)
	user32.NewProc("InvalidateRect").Call(s.ctrl(prefsRows), 0, 1)
	count := tr(fmt.Sprintf("共 %d 项", len(all)), fmt.Sprintf("%d items", len(all)))
	if len(rows) != len(all) {
		count = tr(fmt.Sprintf("%d / %d 项", len(rows), len(all)), fmt.Sprintf("%d / %d items", len(rows), len(all)))
	}
	if hint != "" {
		count = hint
	} else if len(rows) == 0 {
		count = emptyListLabel(p.title, len(all) == 0)
	}
	s.label(prefsCount, count)
	s.buttons()
}

func settingsProc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	s := settingsWindow
	if s != nil && hwnd == s.hwnd {
		switch msg {
		case 0x2b:
			return s.paintItem(l)
		case 0x2c: // WM_MEASUREITEM
			return s.measureItem(l)
		case 0x14:
			return s.paintBackground(w)
		case 0x138, 0x136:
			gdi.NewProc("SetBkMode").Call(w, 1)
			if l == s.ctrl(prefsHeading) {
				gdi.NewProc("SetTextColor").Call(w, settingsInk)
			} else {
				gdi.NewProc("SetTextColor").Call(w, settingsMuted)
			}
			if l == s.ctrl(prefsConfig) || l == s.ctrl(prefsGeneral) {
				return settingsBrush(w, settingsRail)
			}
			return settingsBrush(w, settingsCanvas)
		case 0x134:
			if l == s.ctrl(prefsNav) {
				return settingsBrush(w, settingsRail)
			}
			return settingsBrush(w, settingsCanvas)
		case 0x133:
			return editColors(w, settingsInk)
		}
	}
	if s == nil || s.busy {
		return 0
	}
	if msg == 0x110 { // WM_INITDIALOG
		s.hwnd = hwnd
		s.busy = true
		ok := s.init()
		s.busy = false
		if !ok {
			user32.NewProc("EndDialog").Call(hwnd, ^uintptr(0))
		}
		return 1
	}
	if msg != 0x111 || hwnd != s.hwnd {
		return 0
	}
	id, notification := w&0xffff, w>>16
	if id == formCancel {
		// Closing the window commits valid card input, like leaving the card.
		if s.current() {
			s.busy = true
			s.leaveCard(false)
			s.leaveSceneCard(false)
			s.busy = false
		}
		user32.NewProc("EndDialog").Call(hwnd, 0)
		return 1
	}
	s.busy = true
	defer func() { s.busy = false }()
	if !s.current() {
		s.refresh()
		return 1
	}
	switch id {
	case prefsNav:
		if notification == 1 {
			n := s.send(prefsNav, 0x188, 0, 0)
			if n >= 0 && n < len(settingsPages) {
				s.leaveCard(false)
				s.leaveSceneCard(false)
				s.general, s.genShown = generalNone, generalNone
				s.gs.drag = false
				user32.NewProc("KillTimer").Call(s.ctrl(prefsRows), generalScrollTimer)
				if settingsPage(n) != settingsLines {
					s.restoreLineSearch()
				}
				s.page = settingsPage(n)
				s.label(prefsSearch, s.queries[n])
				s.refresh()
			}
		}
	case prefsSearch:
		if notification == 0x100 || notification == 0x200 {
			user32.NewProc("InvalidateRect").Call(hwnd, 0, 1)
		}
		if notification == 0x300 { // EN_CHANGE
			if q, ok := formText(s.ctrl(prefsSearch)); ok {
				s.visit = nil // A deliberate edit starts a normal search.
				s.queries[s.page] = q
				s.refresh()
			}
		}
	case prefsActions:
		if notification == 0 {
			s.actionMenu()
		}
	case prefsLocateVPN:
		if notification == 0 {
			s.locateSceneVPN()
		}
	case prefsFindScenes:
		if notification == 0 {
			s.findLineScenes()
		}
	case prefsClear:
		s.visit = nil
		s.queries[s.page] = ""
		s.label(prefsSearch, "")
		s.refresh()
	case prefsRows:
		if s.general != generalNone {
			if notification == 2 {
				s.actGeneral(s.send(prefsRows, 0x188, 0, 0))
			}
		} else if notification == 1 {
			s.buttons()
			if s.linesShown() || s.scenesShown() {
				user32.NewProc("InvalidateRect").Call(s.ctrl(prefsRows), 0, 0)
			}
		} else if notification == 2 {
			// On 线路 and 场景 a single click already expands a card.
			if v, ok := s.selectedLineCard(); !s.scenesShown() && (!ok || !v.expandable) {
				s.run(formSave)
			}
		}
	default:
		if notification == 0 {
			s.run(id)
		}
	}
	return 1
}

// All navigation runs under the settings callback guard. Changing the
// visible row here never activates a scene or opens a connection dialog.
func (s *settingsDialog) locateSceneVPN() {
	if !s.current() {
		return
	}
	switch s.page {
	case settingsScenes:
		sel, ok := s.selection()
		if !ok {
			return
		}
		line, found := tray.catalog.settingsSceneVPN(sel.row)
		if !found || s.send(prefsNav, 0x186, uintptr(settingsLines), 0) < 0 {
			return
		}
		s.visit = &settingsLineVisit{query: s.queries[settingsLines], selected: s.selected[settingsLines], sceneOrdinal: sel.row.ordinal}
		s.selected[settingsScenes] = sel.row.id
		s.queries[settingsLines] = fmt.Sprintf("#%d", line.ordinal)
		s.selected[settingsLines] = line.id
		s.page = settingsLines
	case settingsLines:
		if s.visit == nil || s.send(prefsNav, 0x186, uintptr(settingsScenes), 0) < 0 {
			return
		}
		s.restoreLineSearch()
		s.page = settingsScenes
	default:
		return
	}
	s.label(prefsSearch, s.queries[s.page])
	s.refresh()
}

// Called with the settings callback guard held. Keep both page searches
// and their selections. Only the scene results are restricted to this VPN.
func (s *settingsDialog) findLineScenes() {
	if !s.current() {
		return
	}
	switch s.page {
	case settingsLines:
		sel, ok := s.selection()
		if !ok {
			return
		}
		line, ok := tray.catalog.sceneLine(sel.row)
		if !ok || s.send(prefsNav, 0x186, uintptr(settingsScenes), 0) < 0 {
			return
		}
		s.restoreLineSearch()
		s.search.line = line
		s.page = settingsScenes
		s.label(prefsSearch, s.queries[s.page])
	case settingsScenes:
		s.search.line = sceneLineFilter{}
	default:
		return
	}
	s.refresh()
}

func (s *settingsDialog) run(id uintptr) {
	if !s.current() {
		return
	}
	defer func() {
		if tray.quitting {
			return
		}
		if tray.options.dir != s.dir {
			s.queries, s.selected = [len(settingsPages)]string{}, [len(settingsPages)]string{}
			s.label(prefsSearch, "")
		}
		s.refresh()
		refreshTray()
	}()
	switch id {
	case prefsStartup, prefsAppearance, prefsSystem, prefsAbout:
		s.openGeneral(generalButtonPage(id))
	case prefsProfile:
		sourceMenu()
	case prefsManage:
		if previewOnly() || !tray.canStart() || tray.previewLocked {
			return
		}
		// The Mac ⋯ menu: per-configuration actions live in 修改配置.
		busy := restoreAllowed(tray.trayView, tray.homeSession || recState().desired) != nil
		switch pickForWindow(s.hwnd, []menuItem{{title: "从文件导入…"}, {title: "从链接订阅…", disabled: subs.running}, {}, {title: "恢复默认配置…", disabled: busy}}) {
		case 0:
			importLocal(false)
		case 1:
			addSubscription()
		case 3:
			restoreDefaultConfig()
		}
	case prefsAutomatic:
		if tray.canStart() {
			automaticMenu()
		}
	case prefsPlan:
		showScenarioPlan()
	case prefsMappings:
		routingMenu(false)
	case prefsMore:
		switch s.page {
		case settingsLines:
			catalogMenu(true)
		case settingsGroups:
			routingMenu(true)
		case settingsRules:
			manualMenu()
		case settingsScenes:
			catalogMenu(false)
		}
	case prefsSceneLogin, prefsLineLogin:
		if sel, ok := s.selection(); ok && s.canOpenSettingsLogin(sel) &&
			((id == prefsSceneLogin && sel.page == settingsScenes) || (id == prefsLineLogin && sel.page == settingsLines)) {
			s.openSettingsLogin(sel)
		}
	case prefsSceneCheck:
		if sel, ok := s.selection(); ok && sel.page == settingsScenes && !tray.menu && s.check == nil {
			s.openSceneCheck(sel.row)
		}
	case prefsConnect:
		if sel, ok := s.selection(); ok && sel.page == settingsLines && !tray.menu {
			showLineAccount(tray.catalog.accountSelection(sel.row, previewOnly() || tray.previewLocked))
		}
	case prefsQuick:
		if sel, ok := s.selection(); ok {
			current := func() bool { return s.current() && tray.canEdit() }
			tray.catalog.reviewSettingsQuick(sel.page, sel.row, current, func(body string) bool { return message("确认配置变更", body, 0x134) }, changeOnce)
		}
	case prefsAdd:
		if !tray.canEdit() {
			return
		}
		switch s.page {
		case settingsLines:
			s.addLineCard()
		case settingsGroups:
			groupName(lineRow{})
		case settingsRules:
			manualForm(catalogEdit{op: "manualRule", enabled: true}, 0)
		case settingsScenes:
			s.addSceneCard()
		}
	case formSave, prefsRelated:
		if v, ok := s.selectedLineCard(); ok && id == formSave && v.expandable {
			if sel, ok := s.selection(); ok {
				s.toggleCard(sel.row.id)
			}
			return
		}
		// A scene opens as a card in place, never in a dialog.
		if id == formSave && s.scenesShown() {
			if sel, ok := s.selection(); ok {
				s.toggleSceneCard(sel.row.id)
			}
			return
		}
		if sel, ok := s.selection(); ok {
			sel.open(tray.catalog, id == prefsRelated)
		}
	}
}

func (s settingsSelection) open(c catalog, related bool) {
	i := s.row.ordinal - 1
	if related {
		var use lineUse
		switch s.page {
		case settingsLines:
			use = chooseLineReferences(c, c.lines[i], pick, referenceSearch)
		case settingsGroups:
			use = browseReferences(c, s.row.label+" · 含父组", "暂无关联场景", c.groupSceneUses(s.row.id), pick, referenceSearch)
		case settingsRules:
			use = chooseReference(c, s.row.label, c.ruleUses(s.row.id), pick, referenceSearch)
		case settingsScenes:
			mappingMenu(c, c.scenes[i])
			return
		}
		if use.kind != "" {
			openLineUse(c, use)
		}
		return
	}
	switch s.page {
	case settingsLines:
		if s.edit {
			if editableEndpoint(c.lines[i].kind) {
				endpointForm(c.lines[i].kind, c.lines[i].id, false)
				return
			}
			showVPNForm(c.lines[i], i+1, editForm, applyChange)
			return
		}
	case settingsGroups:
		openLineUse(c, lineUse{kind: "group", owner: s.row.id, index: -1})
		return
	case settingsRules:
		r := c.rules[i]
		if s.edit {
			lib, err := currentLibrary()
			if err != nil {
				showError(err)
				return
			}
			e, err := c.manualDraft(lib, r.id)
			if err != nil {
				showError(err)
				return
			}
			manualForm(e, r.refs)
			return
		}
		message("规则详情", s.row.label+"\n\n"+r.summary, 0x40)
		return
	case settingsScenes:
		if s.edit {
			showSceneForm(c.scenes[i])
			return
		}
	}
	message(settingsPages[s.page].title+"详情", s.row.label, 0x40)
}

func (s *settingsDialog) actionIDs() []uintptr {
	ids := []uintptr{prefsRelated}
	switch s.page {
	case settingsLines:
		ids = append(ids, prefsQuick, prefsConnect, prefsLineLogin, prefsFindScenes)
		if s.visit != nil {
			ids = append(ids, prefsLocateVPN)
		}
		ids = append(ids, prefsLatencyOne, prefsLatencyList)
	case settingsGroups:
		ids = append(ids, prefsLatencyOne, prefsLatencyList)
	case settingsScenes:
		ids = append(ids, prefsQuick, prefsSceneCheck, prefsSceneLogin, prefsLocateVPN)
		if s.search.line.id != "" {
			ids = append(ids, prefsFindScenes)
		}
		// On the Mac these live in each scenario card.
		ids = append(ids, prefsMappings, prefsAutomatic, prefsPlan)
	}
	return append(ids, prefsMore)
}
func (s *settingsDialog) actionMenu() {
	ids := s.actionIDs()
	items := make([]menuItem, len(ids))
	for i, id := range ids {
		ctrl := s.ctrl(id)
		label, _ := formText(ctrl)
		enabled, _, _ := user32.NewProc("IsWindowEnabled").Call(ctrl)
		items[i] = menuItem{title: label, disabled: enabled == 0}
	}
	n := pickForWindow(s.hwnd, items)
	if n < 0 || !s.current() {
		return
	}
	switch id := ids[n]; id {
	case prefsLatencyList:
		s.testCurrentList()
	case prefsLatencyOne:
		if sel, ok := s.selection(); ok {
			toggleLatency(s.latencyKey(true), []memberChoice{sel.row})
		}
	case prefsFindScenes:
		s.findLineScenes()
	case prefsLocateVPN:
		s.locateSceneVPN()
	default:
		s.run(id)
	}
}

// latencyKey identifies a settings test. The list control ignores the search
// text; the row control follows the selected row.
func (s *settingsDialog) latencyKey(row bool) latencyControl {
	key := latencyControl{group: fmt.Sprint("settings-", s.page), filtered: !row}
	if row {
		key.line = s.selected[s.page]
	}
	return key
}

func (s *settingsDialog) latencyButtons(row memberChoice, ok bool) {
	s.placeLatencyButton()
	if s.page != settingsLines && s.page != settingsGroups {
		return
	}
	single := "测速所选线路"
	if s.page == settingsGroups {
		single = "整组测速"
	}
	// The Mac LineLatencyBatchButton: the count of testable lines, or 停止本次.
	if d, t, running := latencyRunning(s.latencyKey(false)); running {
		s.label(prefsLatencyList, tr(fmt.Sprintf("停止本次（%d）", t-d), fmt.Sprintf("Stop This Run (%d)", t-d)))
		s.enable(prefsLatencyList, true)
	} else {
		n := s.testableCount()
		s.label(prefsLatencyList, tr(fmt.Sprintf("测当前列表（%d）", n), fmt.Sprintf("Test Current List (%d)", n)))
		s.enable(prefsLatencyList, n > 0)
	}
	user32.NewProc("InvalidateRect").Call(s.ctrl(prefsLatencyList), 0, 0)
	if d, t, running := latencyRunning(s.latencyKey(true)); ok && running {
		single = latencyProgress(d, t)
	}
	s.label(prefsLatencyOne, single)
	s.enable(prefsLatencyOne, ok && row.id != "")
}

// testableCount counts the listed lines a test can reach now: standalone
// candidates, plus lines only the running connection can test.
func (s *settingsDialog) testableCount() int {
	n := len(tray.catalog.latencyScope(s.rows).targets)
	for _, row := range s.rows {
		if tray.catalog.line(row.id).standalone {
			continue
		}
		if _, ok := engineTestable(row.id); ok {
			n++
		}
	}
	return n
}

// testCurrentList starts or stops the list test, like the Mac button.
func (s *settingsDialog) testCurrentList() {
	key := s.latencyKey(false)
	if _, _, running := latencyRunning(key); running {
		toggleLatency(key, s.rows)
		return
	}
	engine := testThroughEngine(s.rows)
	if len(tray.catalog.latencyScope(s.rows).targets) > 0 || engine == 0 {
		toggleLatency(key, s.rows)
	}
}

// placeLatencyButton puts 测当前列表 at the right end of the search row on
// 线路 and 线路组 and shortens the search box to make room.
func (s *settingsDialog) placeLatencyButton() {
	button := s.ctrl(prefsLatencyList)
	show := s.general == generalNone && (s.page == settingsLines || s.page == settingsGroups)
	search := paintRect{136, 38, 136 + 310, 38 + 11}
	clearBox := paintRect{447, 37, 447 + 15, 37 + 13}
	mapDialog := user32.NewProc("MapDialogRect")
	mapDialog.Call(s.hwnd, uintptr(unsafe.Pointer(&search)))
	mapDialog.Call(s.hwnd, uintptr(unsafe.Pointer(&clearBox)))
	var list paintRect
	if !user32Rect(s.ctrl(prefsRows), s.hwnd, &list) {
		return
	}
	shift := int32(0)
	if show {
		u := s.scale()
		w := int32(150*u + .5)
		pad := (search.bottom - search.top) * 3 / 10
		user32.NewProc("SetWindowPos").Call(button, 0, uintptr(list.right-w), uintptr(search.top-pad), uintptr(w), uintptr(search.bottom-search.top+2*pad), 0x54)
		shift = w + int32(8*u+.5)
	} else {
		user32.NewProc("ShowWindow").Call(button, 0)
	}
	user32.NewProc("SetWindowPos").Call(s.ctrl(prefsSearch), 0, uintptr(search.left), uintptr(search.top), uintptr(search.right-search.left-shift), uintptr(search.bottom-search.top), 0x14)
	user32.NewProc("SetWindowPos").Call(s.ctrl(prefsClear), 0, uintptr(clearBox.left-shift), uintptr(clearBox.top), 0, 0, 0x15)
	if shift != s.searchShift {
		s.searchShift = shift
		user32.NewProc("InvalidateRect").Call(s.hwnd, 0, 1)
	}
}
