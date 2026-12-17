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
	user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&r)), settingsBrush(dc, 0xf8f7f6))
	for _, id := range []uintptr{prefsSearch, prefsRows} {
		if user32Rect(s.ctrl(id), s.hwnd, &r) {
			gap := (r.bottom - r.top) / 4
			if id == prefsRows {
				gap = max(2, (r.right-r.left)/110)
			}
			r.left -= gap
			r.right += gap
			r.top -= gap
			r.bottom += gap
			roundedAccountBox(dc, r, 0xffffff, 0xe9e5de, gap*2)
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
	var it struct {
		kind, id, index, action, state uint32
		hwnd, dc                       uintptr
		r                              paintRect
		data                           uintptr
	}
	copyGatewayBytes.Call(uintptr(unsafe.Pointer(&it)), ptr, unsafe.Sizeof(it))
	dc, r := it.dc, it.r
	h := r.bottom - r.top
	if h <= 0 {
		return 0
	}
	bg, fill, ink := uintptr(0xf8f7f6), uintptr(0xffffff), uintptr(0x392f25)
	flags := uintptr(0x8825)
	label := ""
	pad := max(2, h/6)
	list := it.id == prefsNav || it.id == prefsRows
	if list {
		if it.index == ^uint32(0) {
			return 1
		}
		n := int(it.index)
		flags = 0x8824
		if it.id == prefsNav {
			if n >= len(settingsPages) {
				return 1
			}
			label = []string{"◇    ", "◎    ", "≡    ", "◫    "}[n] + settingsPages[n].title
			fill = bg
		} else {
			bg = 0xffffff
			ln := s.send(prefsRows, 0x18a, uintptr(n), 0)
			if ln < 0 || ln > 8192 {
				return 1
			}
			buf := make([]uint16, ln+1)
			if s.send(prefsRows, 0x189, uintptr(n), uintptr(unsafe.Pointer(&buf[0]))) != ln {
				return 1
			}
			label = windows.UTF16ToString(buf)
		}
		if it.state&1 != 0 {
			fill = 0xe8e2de
			ink = 0x362918
			if it.id == prefsRows {
				fill = 0xf4eee5
				ink = 0x624521
			}
		}
	} else {
		label, _ = formText(it.hwnd)
		if it.id == prefsAdd {
			fill, ink = 0xe8e2de, 0x69563a
		} else if it.id == formSave {
			fill, ink = 0x69563a, 0xffffff
		} else if it.id == prefsLibrary || it.id == prefsSources || it.id == prefsAutomatic || it.id == prefsMappings || it.id == prefsPlan || it.id == prefsLineLogin || it.id == prefsSceneLogin {
			fill = bg
			flags = 0x8824
		}
		if it.state&1 != 0 {
			fill = 0x897454
			ink = 0xffffff
		}
		if it.state&4 != 0 {
			fill = 0xf1efed
			ink = 0xa09991
		}
	}
	user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&r)), settingsBrush(dc, bg))
	r.top++
	r.bottom--
	if it.id == prefsRows && s.page == settingsLines && int(it.index) < len(s.rows) {
		row := s.rows[it.index]
		if row.ordinal > 0 && row.ordinal <= len(tray.catalog.lines) {
			l := tray.catalog.lines[row.ordinal-1]
			if l.id == row.id {
				r.top += 2
				r.bottom -= 2
				r.left += 2
				r.right -= 2
				edge := uintptr(0xe6e3df)
				if it.state&1 != 0 {
					edge = 0xad9a85
				}
				roundedAccountBox(dc, r, 0xffffff, edge, h/2)
				draw := func(left, right int32, color uintptr, text string) {
					area := paintRect{left, r.top, right, r.bottom}
					gdi.NewProc("SetBkMode").Call(dc, 1)
					gdi.NewProc("SetTextColor").Call(dc, color)
					user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(wide(text))), ^uintptr(0), uintptr(unsafe.Pointer(&area)), 0x8824)
				}
				w := r.right - r.left
				x := r.left + h/3
				origin := "本地"
				if l.remote {
					origin = "订阅"
				}
				state := "已停用"
				if l.enabled {
					state = "已启用"
				}
				if l.enabled && l.kind == "vpn" {
					state = "需连接"
				}
				draw(x, x+w/6, 0x877c73, "›  "+state)
				draw(x+w/6, r.left+w*58/100, 0x302b25, l.name)
				draw(r.left+w*59/100, r.left+w*81/100, 0x756b61, protocolTitle(l.kind))
				draw(r.left+w*81/100, r.right-h*6/5, 0x877c73, origin)
				toggle := paintRect{r.right - h*6/5, r.top + h/5, r.right - h/5, r.bottom - h/5}
				colour := uintptr(0xd8d3cc)
				if l.enabled {
					colour = 0xff9652
				}
				roundedAccountBox(dc, toggle, colour, colour, h)
				d := toggle.bottom - toggle.top - 4
				knob := toggle.left + 2
				if l.enabled {
					knob = toggle.right - d - 2
				}
				roundedAccountBox(dc, paintRect{knob, toggle.top + 2, knob + d, toggle.bottom - 2}, 0xffffff, 0xffffff, h)
				return 1
			}
		}
	}
	roundedAccountBox(dc, r, fill, fill, h/2)
	r.left += pad
	r.right -= pad
	gdi.NewProc("SetBkMode").Call(dc, 1)
	gdi.NewProc("SetTextColor").Call(dc, ink)
	user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(wide(label))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
	if it.state&16 != 0 && it.state&0x200 == 0 {
		r.top += 2
		r.bottom -= 2
		user32.NewProc("DrawFocusRect").Call(dc, uintptr(unsafe.Pointer(&r)))
	}
	return 1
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
	height := r.bottom - r.top
	x, y := int32(int16(l)), int32(int16(l>>16))
	if x >= r.right-height*6/5-2 && x <= r.right-height/5 && y >= r.top+height/5 && y <= r.bottom-height/5 {
		a := tray.catalog.settingsQuick(settingsLines, s.rows[i], tray.canStart())
		if a.op != "" {
			s.busy = true
			s.run(prefsQuick)
			s.busy = false
		}
	}
	return result
}
