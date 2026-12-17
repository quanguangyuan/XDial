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
		if it.id == formSave {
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
