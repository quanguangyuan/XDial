package main

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

// Keep the native controls, their accessible names, tab order and scrolling.
func settingsBrush(dc, color uintptr) uintptr {
	gdi.NewProc("SetDCBrushColor").Call(dc, color)
	b, _, _ := gdi.NewProc("GetStockObject").Call(18)
	return b
}
func (s *settingsDialog) paintBackground(dc uintptr) uintptr {
	var r paintRect
	user32.NewProc("GetClientRect").Call(s.hwnd, uintptr(unsafe.Pointer(&r)))
	settingsFill(dc, r, settingsCanvas)
	var nav paintRect
	if user32Rect(s.ctrl(prefsNav), s.hwnd, &nav) {
		r.right = nav.right + nav.left
		settingsFill(dc, r, settingsRail)
	}
	if s.general == generalNone && user32Rect(s.ctrl(prefsSearch), s.hwnd, &r) {
		var list paintRect
		if user32Rect(s.ctrl(prefsRows), s.hwnd, &list) {
			pad := (r.bottom - r.top) * 3 / 10
			box := paintRect{list.left, r.top - pad, list.right - s.searchShift, r.bottom + pad}
			edge := uint32(panelEdge)
			if focus, _, _ := user32.NewProc("GetFocus").Call(); focus == s.ctrl(prefsSearch) {
				edge = panelAccent
			}
			tile := panelTile(int(box.right-box.left), int(box.bottom-box.top), panelPaper)
			u := float64(tile.h) / 36
			tile.panelBox(8*u, 1, panelCard, edge)
			tile.symbol(symbolSearch, 10*u, 9*u, 18*u, panelMuted, panelCard)
			tile.dc = dc
			tile.flushAt(box.left, box.top)
		}
	}
	return 1
}
func user32Rect(ctrl, owner uintptr, r *paintRect) bool {
	if ctrl == 0 {
		return false
	}
	p := uintptr(unsafe.Pointer(r))
	ok, _, _ := user32.NewProc("GetWindowRect").Call(ctrl, p)
	if ok == 0 {
		return false
	}
	user32.NewProc("MapWindowPoints").Call(0, owner, p, 2)
	return true
}
func (s *settingsDialog) paintItem(ptr uintptr) uintptr {
	if ptr == 0 {
		return 0
	}
	var it settingsDrawItem
	copyGatewayBytes.Call(uintptr(unsafe.Pointer(&it)), ptr, unsafe.Sizeof(it))
	dc, r := it.dc, it.r
	h := r.bottom - r.top
	if h <= 0 {
		return 0
	}
	if it.id == prefsClear {
		return it.button(settingsCard, false, true)
	}
	if it.id == prefsLatencyList {
		return s.paintLatencyButton(it)
	}
	if it.id != prefsNav && it.id != prefsRows {
		switch it.id {
		case prefsStartup, prefsAppearance, prefsSystem, prefsAbout:
			return it.button(settingsRail, false, true)
		default:
			return it.button(settingsCanvas, it.id == prefsAdd, false)
		}
	}
	selected := it.state&1 != 0
	n := int(it.index)
	if it.id == prefsNav {
		settingsFill(dc, r, settingsRail)
		if n < 0 || n >= len(settingsPages) {
			return 1
		}
		u := float64(h) / 35
		r.top++
		r.bottom--
		tile := panelTile(int(r.right-r.left), int(r.bottom-r.top), panelRail)
		fill, edge := uint32(panelRail), uint32(panelRail)
		if selected {
			fill = panelRailSelection
			edge = fill
		}
		if it.keyboardFocus() {
			edge = panelAccent
		}
		tile.panelBox(7*u, 1.5, fill, edge)
		tile.symbol(prefsSymbol(n), 9*u, (float64(tile.h)-18*u)/2, 18*u, panelAccent, fill)
		tile.dc = dc
		tile.flushAt(r.left, r.top)
		r.left += int32(36 * u)
		panelLabel(dc, r, panelInk, settingsPages[n].title, 0, 14, 400, u)
		return 1
	}
	if s.linesShown() {
		return s.paintLineItem(it)
	}
	if s.scenesShown() {
		return s.paintSceneItem(it)
	}
	settingsFill(dc, r, settingsCanvas)
	if n < 0 || n >= len(s.cards) {
		return 1
	}
	v := s.cards[n]
	u := float64(h) / 54
	if s.general != generalNone {
		return s.paintGeneralRow(dc, r, v, selected, it.keyboardFocus(), s.hoverRow == n+1, u)
	}
	toggle := lineSwitchRect(r)
	r.top += h / 16
	r.bottom -= h / 16
	tile := panelTile(int(r.right-r.left), int(r.bottom-r.top), panelPaper)
	tile.cardArt(s.page, v, selected, it.keyboardFocus(), s.hoverRow == n+1, u)
	tile.dc = dc
	tile.flushAt(r.left, r.top)
	if v.glyph != 0 {
		paintIconGlyph(dc, paintRect{r.left + int32(10*u), r.top, r.left + int32(38*u), r.bottom}, panelAccent, v.glyph, u)
	}
	w := r.right - r.left
	right := r.right - int32(36*u)
	if v.canToggle {

		right = toggle.left - int32(12*u)
	}
	nameEnd := r.left + w*51/100
	if v.detail == v.name {
		v.detail = ""
	}
	panelLabel(dc, paintRect{r.left + int32(47*u), r.top, nameEnd, r.bottom}, panelInk, v.name, 0, 14, 500, u)
	stateX := right - int32(80*u)
	panelLabel(dc, paintRect{nameEnd + int32(6*u), r.top, stateX - int32(5*u), r.bottom}, panelMuted, v.detail, 2, 12, 400, u)
	ink := uint32(panelMuted)
	if s.page == settingsScenes && v.active {
		ink = panelAccent
	}
	panelLabel(dc, paintRect{stateX, r.top, right, r.bottom}, ink, v.state, 2, 12, 400, u)
	return 1
}

func lineSwitchRect(r paintRect) paintRect {
	h := r.bottom - r.top
	return paintRect{r.right - h*49/54, r.top + h*17/54, r.right - h*13/54, r.bottom - h*17/54}
}

var lineListControls = windows.NewLazySystemDLL("comctl32.dll")
var lineListCallback = windows.NewCallback(lineListProc)

// Keep selection and scrolling native. Require a press and release on the
// same accessory so a drag across the row cannot open a dialog.
func lineListProc(h uintptr, msg uint32, w, l, id, data uintptr) uintptr {
	s := settingsWindow
	if s != nil && s.general != generalNone {
		if r, ok := s.generalListMessage(h, msg, w, l); ok {
			return r
		}
	}
	if s != nil && s.linesShown() {
		if r, ok := s.cardListMessage(h, msg, w, l); ok {
			return r
		}
	} else if s != nil && s.scenesShown() {
		if r, ok := s.sceneListMessage(h, msg, w, l); ok {
			return r
		}
	}
	result, _, _ := lineListControls.NewProc("DefSubclassProc").Call(h, uintptr(msg), w, l)
	// The expanded card's controls follow the list when it scrolls.
	switch msg {
	case 0x100, 0x113, 0x115, 0x200, 0x201, 0x202, 0x20a: // keys, timer, scroll, mouse, wheel
		if s != nil && s.linesShown() && len(s.lc.hwnds) > 0 && s.send(prefsRows, 0x18e, 0, 0) != s.lc.top {
			s.placeCardControls()
			user32.NewProc("InvalidateRect").Call(h, 0, 0)
		}
		if s != nil && s.scenesShown() && s.sc.hwnds[0] != 0 && s.send(prefsRows, 0x18e, 0, 0) != s.sc.top {
			s.placeSceneControls()
			user32.NewProc("InvalidateRect").Call(h, 0, 0)
		}
	}
	if s == nil || s.busy || !s.current() || (msg != 0x200 && msg != 0x201 && msg != 0x202 && msg != 0x2a3) {
		return result
	}
	if msg == 0x2a3 {
		s.hoverRow = 0
		s.pressedRow = 0
		user32.NewProc("InvalidateRect").Call(h, 0, 0)
		return result
	}
	hit := s.send(prefsRows, 0x1a9, 0, l) // LB_ITEMFROMPOINT
	i := hit & 0xffff
	var r paintRect
	x, y := int32(int16(l)), int32(int16(l>>16))
	if hit>>16 != 0 || i >= s.itemCount() || s.send(prefsRows, 0x198, uintptr(i), uintptr(unsafe.Pointer(&r))) < 0 || y < r.top || y >= r.bottom {
		i = -1
	}
	if msg == 0x200 {
		if s.hoverRow != i+1 {
			if s.hoverRow == 0 {
				var ev struct {
					size, flags uint32
					hwnd        uintptr
					ms          uint32
				}
				ev.size, ev.flags, ev.hwnd = uint32(unsafe.Sizeof(ev)), 2, h
				user32.NewProc("TrackMouseEvent").Call(uintptr(unsafe.Pointer(&ev)))
			}
			s.hoverRow = i + 1
			user32.NewProc("InvalidateRect").Call(h, 0, 0)
		}
		return result
	}
	if s.general != generalNone {
		if msg == 0x201 {
			s.pressedRow = i + 1
		} else if msg == 0x202 {
			pressed := s.pressedRow
			s.pressedRow = 0
			if i >= 0 && pressed == i+1 {
				s.busy = true
				s.actGeneral(i)
				s.busy = false
			}
		}
		return result
	}
	if s.linesShown() {
		s.lineCardMouse(msg, i, x)
		return result
	}
	if s.scenesShown() {
		s.sceneCardMouse(msg, i, x)
		return result
	}
	pressed := s.pressedRow
	s.pressedRow = 0
	if i < 0 || i != s.send(prefsRows, 0x188, 0, 0) {
		return result
	}
	target := lineSwitchRect(r)
	action := uintptr(prefsQuick)
	if !s.cards[i].canToggle {
		action = formSave
		target = paintRect{r.right - (r.bottom-r.top)*2/3, r.top + 3, r.right, r.bottom - 3}
	}
	if x < target.left || x >= target.right || y < target.top || y >= target.bottom {
		return result
	}
	if msg == 0x201 {
		s.pressedRow = i + 1
	} else if pressed == i+1 {
		s.busy = true
		s.run(action)
		s.busy = false
	}
	return result
}

func rgb(bgr uintptr) uint32 { return uint32((bgr&255)<<16 | bgr&0xff00 | bgr>>16) }
func panelRect(dc uintptr, r paintRect, bg, fill, edge uint32, radius, stroke float64) {
	if r.right <= r.left || r.bottom <= r.top {
		return
	}
	tile := panelTile(int(r.right-r.left), int(r.bottom-r.top), bg)
	tile.panelBox(radius, stroke, fill, edge)
	tile.dc = dc
	tile.flushAt(r.left, r.top)
}
func panelLabel(dc uintptr, r paintRect, ink uint32, label string, align uintptr, pt, weight int, u float64) {
	if label == "" || r.right <= r.left {
		return
	}
	label = uiText(label)
	face := fitFace(dc, [3]int{int(float64(pt)*u + .5), weight, 0}, "Microsoft YaHei UI", label, r.right-r.left)
	old, _, _ := gdi.NewProc("SelectObject").Call(dc, face)
	defer gdi.NewProc("SelectObject").Call(dc, old)
	settingsText(dc, r, colorRef(ink), label, align)
}

// paintIconGlyph centers one scene icon glyph from the icon font.
func paintIconGlyph(dc uintptr, r paintRect, ink uint32, glyph rune, u float64) {
	face := cachedFace([3]int{int(16*u + .5), 400, 2}, sceneIconFont)
	old, _, _ := gdi.NewProc("SelectObject").Call(dc, face)
	defer gdi.NewProc("SelectObject").Call(dc, old)
	gdi.NewProc("SetBkMode").Call(dc, 1)
	gdi.NewProc("SetTextColor").Call(dc, colorRef(ink))
	user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(wide(string(glyph)))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x20|4|1|0x800) // SINGLELINE|VCENTER|CENTER|NOPREFIX
}

// The non-themed dialog does not reliably support EM_SETCUEBANNER. Paint
// a hint only on an empty, unfocused field. Never touch its native value.
var searchCallback = windows.NewCallback(searchProc)

func searchProc(h uintptr, msg uint32, w, l, id, data uintptr) uintptr {
	result, _, _ := lineListControls.NewProc("DefSubclassProc").Call(h, uintptr(msg), w, l)
	s := settingsWindow
	if msg != 0xf || s == nil || s.queries[s.page] != "" {
		return result
	}
	if f, _, _ := user32.NewProc("GetFocus").Call(); f == h {
		return result
	}
	dc, _, _ := user32.NewProc("GetDC").Call(h)
	if dc == 0 {
		return result
	}
	defer user32.NewProc("ReleaseDC").Call(h, dc)
	var r paintRect
	user32.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&r)))
	hint := searchHint(settingsPages[s.page].title)
	if s.page == settingsScenes {
		hint = "搜索场景名称或 ip=…"
	}
	panelLabel(dc, r, panelMuted, hint, 0, 13, 400, float64(r.bottom)/23)
	return result
}

// paintLatencyButton draws the borderless Mac 测当前列表: ↻ and the label.
func (s *settingsDialog) paintLatencyButton(it settingsDrawItem) uintptr {
	dc, r := it.dc, it.r
	settingsFill(dc, r, settingsCanvas)
	u := s.scale()
	ink := uint32(panelAccent)
	if it.state&4 != 0 { // ODS_DISABLED
		ink = panelDisabled
	}
	if it.keyboardFocus() || it.state&1 != 0 {
		panelRect(dc, r, panelPaper, panelHover, panelHoverEdge, 6*u, 1)
	}
	glyph := '\ue72c' // Refresh
	label, _ := formText(s.ctrl(prefsLatencyList))
	if _, _, running := latencyRunning(s.latencyKey(false)); running {
		glyph = '\ue71a' // Stop
	}
	g := int32(20*u + .5)
	paintIconGlyph(dc, paintRect{r.left + int32(4*u+.5), r.top, r.left + int32(4*u+.5) + g, r.bottom}, ink, glyph, u)
	panelLabel(dc, paintRect{r.left + int32(6*u+.5) + g, r.top, r.right - int32(2*u+.5), r.bottom}, ink, label, 0, 12, 400, u)
	return 1
}
