package main

import "unsafe"

// Controls that only belong to the 配置 list pages.
var listOnlyControls = []uintptr{prefsSearch, prefsCount, prefsActions, formSave, prefsAdd}

func (s *settingsDialog) place(id uintptr, x, y, w, h int32) {
	r := paintRect{x, y, x + w, y + h}
	user32.NewProc("MapDialogRect").Call(s.hwnd, uintptr(unsafe.Pointer(&r)))
	user32.NewProc("SetWindowPos").Call(s.ctrl(id), 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0x14) // SWP_NOZORDER|SWP_NOACTIVATE
}

// A 通用 page uses the whole content area for its rows, like the Mac form.
func (s *settingsDialog) layoutPage() {
	want := 1
	if s.general != generalNone {
		want = 2
	}
	if s.placed == want {
		return
	}
	s.placed = want
	show := uintptr(5)
	if s.general != generalNone {
		show = 0
		user32.NewProc("ShowWindow").Call(s.ctrl(prefsClear), 0)
		s.place(prefsRows, 116, 36, 352, 220)
		s.send(prefsNav, 0x186, ^uintptr(0), 0) // no 配置 page is selected
	} else {
		s.place(prefsRows, 116, 58, 352, 168)
	}
	for _, id := range listOnlyControls {
		user32.NewProc("ShowWindow").Call(s.ctrl(id), show)
	}
	user32.NewProc("InvalidateRect").Call(s.hwnd, 0, 1)
}

func (s *settingsDialog) openGeneral(p generalPage) {
	if p == generalNone {
		return
	}
	s.leaveCard(false)
	s.restoreLineSearch()
	s.general = p
	s.refresh()
}

func (s *settingsDialog) refreshGeneral() {
	s.label(prefsHeading, generalTitles[s.general])
	s.label(prefsStatus, "")
	s.generalRows = generalRows(s.general, generalSnapshot())
	// The rows are painted by generalListMessage; the list box stays empty
	// so it never scrolls by whole items.
	s.send(prefsRows, 0x184, 0, 0) // LB_RESETCONTENT
	s.rows = nil
	s.cards = make([]settingsSummary, len(s.generalRows))
	for i, r := range s.generalRows {
		s.cards[i] = r.summary()
	}
	if s.genShown != s.general {
		s.genShown = s.general
		s.gs.jump(0)
		s.genFocus = -1
		s.generalFocusMove(1)
	}
	s.hoverRow, s.pressedRow = 0, 0
	s.generalRelayout(s.ctrl(prefsRows))
	user32.NewProc("InvalidateRect").Call(s.ctrl(prefsRows), 0, 1)
}

func (s *settingsDialog) actGeneral(i int) {
	if s.general == generalNone || i < 0 || i >= len(s.generalRows) {
		return
	}
	page := s.general
	generalAct(s.generalRows[i])
	if settingsWindow == s && s.general == page {
		s.refresh()
	}
}

// One 通用 row: the name with its footnote below, the value at the right and
// a switch or chevron, as on the Mac. A note row is a plain paragraph.
func (s *settingsDialog) paintGeneralRow(dc uintptr, r paintRect, v settingsSummary, selected, focus, hover bool, u float64) uintptr {
	h := r.bottom - r.top
	if v.note {
		face := cachedFace([3]int{int(12*u + .5), 400, 0}, "Microsoft YaHei UI")
		old, _, _ := gdi.NewProc("SelectObject").Call(dc, face)
		defer gdi.NewProc("SelectObject").Call(dc, old)
		box := paintRect{r.left + int32(14*u), r.top + int32(10*u), r.right - int32(14*u), r.bottom - int32(4*u)}
		gdi.NewProc("SetBkMode").Call(dc, 1)
		gdi.NewProc("SetTextColor").Call(dc, colorRef(panelMuted))
		user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(wide(uiText(v.name)))), ^uintptr(0), uintptr(unsafe.Pointer(&box)), 0x2810) // WORDBREAK|NOPREFIX|EDITCONTROL
		return 1
	}
	r.top += h / 16
	r.bottom -= h / 16
	tile := panelTile(int(r.right-r.left), int(r.bottom-r.top), panelPaper)
	tile.cardArt(settingsLines, v, selected, focus, hover && !v.dim, u)
	if v.progress != nil {
		tile.updateProgress(*v.progress, u)
	}
	tile.dc = dc
	tile.flushAt(r.left, r.top)
	ink, muted := uint32(panelInk), uint32(panelMuted)
	if v.dim {
		ink = muted
	}
	right := r.right - int32(36*u)
	if v.canToggle {
		right = lineSwitchRect(r).left - int32(12*u)
	} else if !v.action {
		right = r.right - int32(16*u)
	}
	stateW := int32(0)
	if v.state != "" {
		stateW = int32(96 * u)
		panelLabel(dc, paintRect{right - stateW, r.top, right, r.bottom}, muted, v.state, 2, 12, 400, u)
	}
	left := r.left + int32(16*u)
	textRight := right - stateW - int32(8*u)
	if v.progress != nil {
		panelLabel(dc, paintRect{left, r.top, textRight, r.bottom - int32(10*u)}, ink, v.name, 0, 14, 500, u)
		return 1
	}
	if v.detail == "" {
		panelLabel(dc, paintRect{left, r.top, textRight, r.bottom}, ink, v.name, 0, 14, 500, u)
		return 1
	}
	mid := r.top + (r.bottom-r.top)/2
	panelLabel(dc, paintRect{left, r.top + int32(3*u), textRight, mid + int32(2*u)}, ink, v.name, 0, 14, 500, u)
	panelLabel(dc, paintRect{left, mid, textRight, r.bottom - int32(5*u)}, muted, v.detail, 0, 11, 400, u)
	return 1
}
