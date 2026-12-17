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
	if user32Rect(s.ctrl(prefsSearch), s.hwnd, &r) {
		gap := (r.bottom - r.top) / 3
		roundedAccountBox(dc, paintRect{r.left - 2*gap, r.top - gap, r.right + 2*gap, r.bottom + gap}, 0xffffff, settingsEdge, 3*gap)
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
	if it.id != prefsNav && it.id != prefsRows {
		switch it.id {
		case prefsLibrary, prefsSources, prefsAutomatic, prefsMappings, prefsPlan:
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
		r.top++
		r.bottom--
		if selected {
			roundedAccountBox(dc, r, 0xddd7d1, 0xddd7d1, h/2)
		}
		settingsText(dc, paintRect{r.left, r.top, r.left + h, r.bottom}, settingsBlue, []string{"◎", "◇", "≡", "◫"}[n], 1)
		r.left += h
		settingsText(dc, r, settingsInk, settingsPages[n].title, 0)
		it.focus(r)
		return 1
	}
	settingsFill(dc, r, settingsCanvas)
	if n < 0 || n >= len(s.cards) {
		return 1
	}
	v := s.cards[n]
	edge := uintptr(settingsEdge)
	if selected {
		edge = 0xdeae80
	}
	toggle := lineSwitchRect(r)
	r.top += h / 14
	r.bottom -= h / 14
	r.left++
	r.right--
	roundedAccountBox(dc, r, 0xffffff, edge, h/2)
	w := r.right - r.left
	col := func(x, y int32, color uintptr, label string, align uintptr) {
		settingsText(dc, paintRect{x, r.top, y, r.bottom}, color, label, align)
	}
	left := r.left + h/3
	if s.page == settingsScenes && v.active {
		col(left, left+h/2, settingsBlue, "✓", 0)
		left += h / 2
	}
	col(left, r.left+w*46/100, settingsInk, v.name, 0)
	col(r.left+w*48/100, r.left+w*72/100, settingsMuted, v.detail, 0)
	end := r.right - h/3
	if v.canToggle {
		paintSwitch(dc, toggle, v.active)
		end = toggle.left - h/4
	}
	ink := uintptr(settingsMuted)
	if s.page == settingsScenes && v.active {
		ink = settingsBlue
	}
	col(r.left+w*73/100, end, ink, v.state, 2)
	it.focus(r)
	return 1
}

func lineSwitchRect(r paintRect) paintRect {
	h := r.bottom - r.top
	return paintRect{r.right - h*6/5, r.top + h/4, r.right - h/4, r.bottom - h/4}
}

var lineListControls = windows.NewLazySystemDLL("comctl32.dll")
var lineListCallback = windows.NewCallback(lineListProc)

// Let the native list handle selection, accessibility and scrolling. Only a
// release on the actual switch of the selected row invokes the reviewed action.
func lineListProc(h uintptr, msg uint32, w, l, id, data uintptr) uintptr {

	result, _, _ := lineListControls.NewProc("DefSubclassProc").Call(h, uintptr(msg), w, l)
	s := settingsWindow
	if msg != 0x202 || s == nil || s.busy || s.page != settingsLines || h != s.ctrl(prefsRows) || !s.current() {
		return result
	}
	i := s.send(prefsRows, 0x188, 0, 0)
	if i < 0 || i >= len(s.rows) {
		return result
	}
	var r paintRect
	if s.send(prefsRows, 0x198, uintptr(i), uintptr(unsafe.Pointer(&r))) < 0 {
		return result
	}
	target := lineSwitchRect(r)
	x, y := int32(int16(l)), int32(int16(l>>16))
	if x >= target.left && x < target.right && y >= target.top && y < target.bottom {
		a := tray.catalog.settingsQuick(settingsLines, s.rows[i], tray.canStart())
		if a.op != "" {
			s.busy = true
			s.run(prefsQuick)
			s.busy = false
		}
	}
	return result
}
