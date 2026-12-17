package main

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

// COLORREF values (BGR). The settings and modal editors share one palette.
const (
	settingsCanvas = 0xf5f3f1
	settingsRail   = 0xeeeae7
	settingsInk    = 0x302820
	settingsMuted  = 0x766b62
	settingsBlue   = 0xcf6922
	settingsEdge   = 0xe8e4df
)

type settingsDrawItem struct {
	kind, id, index, action, state uint32
	hwnd, dc                       uintptr
	r                              paintRect
	data                           uintptr
}

func settingsText(dc uintptr, r paintRect, color uintptr, label string, align uintptr) {
	if r.left >= r.right || label == "" {
		return
	}
	gdi.NewProc("SetBkMode").Call(dc, 1)
	gdi.NewProc("SetTextColor").Call(dc, color)
	user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(wide(label))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x8824|align)
}
func settingsFill(dc uintptr, r paintRect, color uintptr) {
	user32.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&r)), settingsBrush(dc, color))
}
func paintFormBackground(hwnd, dc uintptr) uintptr {
	var r paintRect
	user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&r)))
	settingsFill(dc, r, settingsCanvas)
	gap := max(4, (r.right-r.left)/65)
	focus, _, _ := user32.NewProc("GetFocus").Call()
	for i, f := range formDraft {
		if len(f.Choices) > 0 {
			continue
		}
		ctrl, _, _ := user32.NewProc("GetDlgItem").Call(hwnd, uintptr(formFirst+i))
		if !user32Rect(ctrl, hwnd, &r) {
			continue
		}
		edge := uintptr(settingsEdge)
		if focus == ctrl && !f.ReadOnly {
			edge = settingsBlue
		}
		roundedAccountBox(dc, paintRect{r.left - gap*3/2, r.top - gap, r.right + gap*3/2, r.bottom + gap}, 0xffffff, edge, gap*3)
	}
	return 1
}
func paintSwitch(dc uintptr, r paintRect, on bool) {
	h := r.bottom - r.top
	track := uintptr(0xcac4bd)
	if on {
		track = 0xea8932
	}
	roundedAccountBox(dc, r, track, track, h)
	pad := max(2, h/10)
	x := r.left
	if on {
		x = r.right - h
	}
	roundedAccountBox(dc, paintRect{x + pad, r.top + pad, x + h - pad, r.bottom - pad}, 0xffffff, 0xffffff, h)
}
func paintFormButton(ptr uintptr) uintptr {
	if ptr == 0 {
		return 0
	}
	var it settingsDrawItem
	copyGatewayBytes.Call(uintptr(unsafe.Pointer(&it)), ptr, unsafe.Sizeof(it))
	return it.button(settingsCanvas, it.id == formSave, false)
}
func (it settingsDrawItem) button(bg uintptr, primary, flat bool) uintptr {
	dc, r := it.dc, it.r
	settingsFill(dc, r, bg)
	h := r.bottom - r.top
	i := int(it.id) - formFirst
	if i >= 0 && i < len(formDraft) && formDraft[i].Toggle {
		paintSwitch(dc, paintRect{r.right - h*6/5, r.top + h/5, r.right, r.bottom - h/5}, formDraft[i].Selected == 0)
	} else {
		fill, ink := uintptr(0xffffff), uintptr(settingsInk)
		if primary {
			fill, ink = settingsBlue, 0xffffff
		}
		if flat {
			fill = bg
		}
		if it.state&1 != 0 {
			fill, ink = 0xad5518, 0xffffff
		}
		if it.state&4 != 0 {
			fill, ink = bg, 0x928b85
		}
		roundedAccountBox(dc, r, fill, fill, h)
		label, _ := formText(it.hwnd)
		align := uintptr(1)
		if flat {
			r.left += h / 3
			align = 0
		}
		settingsText(dc, r, ink, label, align)
	}
	it.focus(r)
	return 1
}
func (it settingsDrawItem) focus(r paintRect) {
	if it.state&16 != 0 && it.state&0x200 == 0 {
		r.left += 4
		r.right -= 4
		r.top += 3
		r.bottom -= 3
		user32.NewProc("DrawFocusRect").Call(it.dc, uintptr(unsafe.Pointer(&r)))
	}
}

// The list popup, selection and keyboard input stay with the native combo.
// Only paint the closed field using the same corner radius as the edits.
var formChoiceCallback = windows.NewCallback(formChoiceProc)

func formChoiceProc(h uintptr, msg uint32, w, l, id, data uintptr) uintptr {
	if msg != 0xf {
		result, _, _ := lineListControls.NewProc("DefSubclassProc").Call(h, uintptr(msg), w, l)
		return result
	}
	var ps struct {
		dc              uintptr
		erase           int32
		bounds          paintRect
		restore, update int32
		reserved        [32]byte
	}
	dc, _, _ := user32.NewProc("BeginPaint").Call(h, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return 0
	}
	defer user32.NewProc("EndPaint").Call(h, uintptr(unsafe.Pointer(&ps)))
	var r paintRect
	user32.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&r)))
	height := r.bottom - r.top
	settingsFill(dc, r, settingsCanvas)
	focus, _, _ := user32.NewProc("GetFocus").Call()
	edge, ink := uintptr(settingsEdge), uintptr(settingsInk)
	if focus == h {
		edge = settingsBlue
	}
	if enabled, _, _ := user32.NewProc("IsWindowEnabled").Call(h); enabled == 0 {
		ink = settingsMuted
	}
	roundedAccountBox(dc, r, 0xffffff, edge, height/2)
	font, _, _ := user32.NewProc("SendMessageW").Call(h, 0x31, 0, 0)
	if font != 0 {
		old, _, _ := gdi.NewProc("SelectObject").Call(dc, font)
		defer gdi.NewProc("SelectObject").Call(dc, old)
	}
	label, _ := formText(h)
	settingsText(dc, paintRect{height / 2, 0, r.right - height, height}, ink, label, 0)
	settingsText(dc, paintRect{r.right - height, 0, r.right, height}, settingsMuted, "▾", 1)
	return 0
}
