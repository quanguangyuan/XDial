package main

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

// Native controls take BGR COLORREF values. Derive them from the same RGB
// colors used for their surroundings so the two never drift apart.
var (
	settingsCanvas = colorRef(panelPaper)
	settingsRail   = colorRef(panelRail)
	settingsInk    = colorRef(panelInk)
	settingsMuted  = colorRef(panelMuted)
	settingsAccent = colorRef(panelAccent)
	settingsEdge   = colorRef(panelEdge)
)

func colorRef(c uint32) uintptr { return uintptr(rgb(uintptr(c))) }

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
			edge = settingsAccent
		}
		panelRect(dc, paintRect{r.left - gap*3/2, r.top - gap, r.right + gap*3/2, r.bottom + gap}, panelPaper, panelCard, rgb(edge), float64(gap), 1)
	}
	return 1
}
func paintSwitch(dc uintptr, r paintRect, on bool) {
	h := r.bottom - r.top
	track := colorRef(panelSwitchOff)
	if on {
		track = settingsAccent
	}
	roundedAccountBox(dc, r, track, track, h)
	pad := max(2, h/10)
	x := r.left
	if on {
		x = r.right - h
	}
	knob := colorRef(knobColor(on))
	roundedAccountBox(dc, paintRect{x + pad, r.top + pad, x + h - pad, r.bottom - pad}, knob, knob, h)
}
func paintFormButton(ptr uintptr) uintptr {
	if ptr == 0 {
		return 0
	}
	var it settingsDrawItem
	copyGatewayBytes.Call(uintptr(unsafe.Pointer(&it)), ptr, unsafe.Sizeof(it))
	return it.button(settingsCanvas, it.id == formSave, false)
}
func (it settingsDrawItem) keyboardFocus() bool { return it.state&16 != 0 && it.state&0x200 == 0 }
func (it settingsDrawItem) button(bg uintptr, primary, flat bool) uintptr {
	dc, r := it.dc, it.r
	h := r.bottom - r.top
	if h <= 0 || r.right <= r.left {
		return 0
	}
	i := int(it.id) - formFirst
	if i >= 0 && i < len(formDraft) && formDraft[i].Toggle {
		settingsFill(dc, r, bg)
		if it.keyboardFocus() {
			panelRect(dc, r, rgb(bg), panelSelection, panelAccent, 6, 1.5)
		}
		paintSwitch(dc, paintRect{r.right - h*6/5 - 4, r.top + h/5, r.right - 4, r.bottom - h/5}, formDraft[i].Selected == 0)
		return 1
	}
	paper := rgb(bg)
	fill, ink, edge := panelCard, panelInk, panelEdge
	if flat || it.id == prefsClear || it.id == loginReveal || it.id == accountForget {
		fill, edge = paper, paper
	}
	if primary {
		fill, ink, edge = panelAccent, panelOnAccent, panelAccent
	}
	if it.state&1 != 0 {
		fill = blend(fill, panelHeaderEnd, .14)
		edge = fill
	}
	if w := settingsWindow; w != nil && w.general != generalNone && generalButtonPage(uintptr(it.id)) == w.general {
		fill, edge = panelRailSelection, panelRailSelection
	}
	if it.state&4 != 0 {
		fill, ink, edge = paper, panelDisabled, paper
	}
	border := 1.
	if it.keyboardFocus() {
		edge = panelAccent
		border = 2
		if primary {
			edge = panelAccentFocus
		}
	}
	u := float64(h) / 34
	tile := panelTile(int(r.right-r.left), int(h), paper)
	if primary && it.state&5 == 0 {
		tile.panelRows(7*u, border, edge, func(t float64) uint32 { return blend(panelAccent, panelAccentShade, t) })
	} else {
		tile.panelBox(7*u, border, fill, edge)
	}
	label, _ := formText(it.hwnd)
	align := uintptr(1)
	switch it.id {
	case prefsAdd:
		tile.symbol(symbolAdd, 10*u, 9*u, 16*u, ink, fill)
		r.left += h * 3 / 4
		if settingsWindow != nil && settingsWindow.page == settingsLines {
			tile.symbol(symbolDown, float64(tile.w)-22*u, 10*u, 14*u, ink, fill)
			r.right -= h * 2 / 3
		}
	case prefsProfile:
		tile.symbol(symbolDown, float64(tile.w)-22*u, 10*u, 14*u, ink, fill)
		r.right -= h * 2 / 3
	case prefsClear, prefsActions, prefsManage:
		icon := symbolMore
		if it.id == prefsClear {
			icon = symbolClear
		}
		tile.symbol(icon, (float64(tile.w)-18*u)/2, 8*u, 18*u, ink, fill)
		label = ""
	case prefsStartup, prefsAppearance, prefsSystem, prefsAbout:
		icon := map[uint32]prefsSymbol{prefsStartup: symbolPower, prefsAppearance: symbolAppearance, prefsSystem: symbolShield, prefsAbout: symbolInfo}[it.id]
		tint := panelMuted
		if it.state&4 != 0 {
			tint = ink
		}
		tile.symbol(icon, 9*u, 8*u, 18*u, tint, fill)
		r.left += h * 18 / 17
		align = 0
	case loginReveal, accountForget:
		if it.state&4 == 0 {
			ink = panelAccent
			if it.id == accountForget {
				ink = panelDanger
			}
		}
	}
	tile.dc = dc
	tile.flushAt(it.r.left, it.r.top)
	panelLabel(dc, r, ink, label, align, 13, 400, u)
	return 1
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
	// Reference data 1: the combo sits on a white 线路 card.
	bg, paper := settingsCanvas, uint32(panelPaper)
	if data == 1 {
		bg, paper = settingsCard, panelCard
	}
	settingsFill(dc, r, bg)
	focus, _, _ := user32.NewProc("GetFocus").Call()
	edge, ink := uintptr(settingsEdge), uintptr(settingsInk)
	if focus == h {
		edge = settingsAccent
	}
	if enabled, _, _ := user32.NewProc("IsWindowEnabled").Call(h); enabled == 0 {
		ink = settingsMuted
	}
	panelRect(dc, r, paper, panelCard, rgb(edge), float64(height)/5, 1)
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
