package main

import "unsafe"

// The 通用 pages draw their own rows inside the list control and scroll by
// pixels with eased wheel movement and a thin overlay bar, like the Mac form.
// The list box itself holds no items there, so its native item scrolling and
// scroll bar never appear.

const generalScrollTimer = 0x5c51

func (s *settingsDialog) generalScale() float64 { return float64(s.dpiOr96()) / 96 }

// generalLayout measures every row for the current width; paragraphs wrap.
func (s *settingsDialog) generalLayout(dc uintptr, width, view int) {
	u := s.generalScale()
	heights := make([]int, len(s.cards))
	face := cachedFace([3]int{int(12*u + .5), 400, 0}, "Microsoft YaHei UI")
	for i, v := range s.cards {
		heights[i] = int(54 * u)
		if !v.note || dc == 0 {
			continue
		}
		old, _, _ := gdi.NewProc("SelectObject").Call(dc, face)
		box := paintRect{0, 0, int32(width) - int32(28*u), 0}
		user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(wide(uiText(v.name)))), ^uintptr(0), uintptr(unsafe.Pointer(&box)), 0x2c10) // CALCRECT|WORDBREAK|NOPREFIX|EDITCONTROL
		gdi.NewProc("SelectObject").Call(dc, old)
		if h := int(box.bottom) + int(14*u); h > heights[i] {
			heights[i] = h
		}
	}
	s.gs.layout(heights, view)
}

func (s *settingsDialog) generalRelayout(h uintptr) {
	var r paintRect
	user32.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&r)))
	dc, _, _ := user32.NewProc("GetDC").Call(h)
	s.generalLayout(dc, int(r.right), int(r.bottom))
	if dc != 0 {
		user32.NewProc("ReleaseDC").Call(h, dc)
	}
}

func (s *settingsDialog) paintGeneralList(h uintptr) {
	var ps struct {
		dc              uintptr
		erase           int32
		bounds          paintRect
		restore, update int32
		reserved        [32]byte
	}
	dc, _, _ := user32.NewProc("BeginPaint").Call(h, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	defer user32.NewProc("EndPaint").Call(h, uintptr(unsafe.Pointer(&ps)))
	var r paintRect
	user32.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&r)))
	w, ht := int(r.right), int(r.bottom)
	if w <= 0 || ht <= 0 || w > 4000 || ht > 4000 {
		return
	}
	mem, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
	if mem == 0 {
		return
	}
	defer gdi.NewProc("DeleteDC").Call(mem)
	bmp, _, _ := gdi.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(w), uintptr(ht))
	if bmp == 0 {
		return
	}
	defer gdi.NewProc("DeleteObject").Call(bmp)
	old, _, _ := gdi.NewProc("SelectObject").Call(mem, bmp)
	defer gdi.NewProc("SelectObject").Call(mem, old)

	u := s.generalScale()
	s.generalLayout(mem, w, ht)
	settingsFill(mem, r, settingsCanvas)
	focused, _, _ := user32.NewProc("GetFocus").Call()
	right := int32(w)
	thumbTop, thumbH, scrolls := s.gs.thumb(int(24 * u))
	if scrolls {
		right -= int32(10 * u)
	}
	off := s.gs.pos()
	for i, v := range s.cards {
		top := s.gs.tops[i] - off
		if top >= ht || top+s.gs.heights[i] <= 0 {
			continue
		}
		row := paintRect{0, int32(top), right, int32(top + s.gs.heights[i])}
		focus := focused == h && s.genFocus == i
		s.paintGeneralRow(mem, row, v, focus, focus, s.hoverRow == i+1, u)
	}
	if scrolls {
		bar := paintRect{int32(w) - int32(7*u), int32(thumbTop) + int32(2*u), int32(w) - int32(2*u), int32(thumbTop+thumbH) - int32(2*u)}
		fill := uint32(panelMuted)
		if s.gs.drag {
			fill = panelInk
		}
		panelRect(mem, bar, panelPaper, fill, fill, 2.5*u, 0)
	}
	gdi.NewProc("BitBlt").Call(dc, 0, 0, uintptr(w), uintptr(ht), mem, 0, 0, 0xcc0020)
}

func (s *settingsDialog) generalAnimate(h uintptr) {
	user32.NewProc("SetTimer").Call(h, generalScrollTimer, 15, 0)
	user32.NewProc("InvalidateRect").Call(h, 0, 0)
}

// generalFocusMove moves keyboard focus to the next row that can be acted
// on, skipping paragraphs and dimmed options.
func (s *settingsDialog) generalFocusMove(dir int) {
	for i := s.genFocus + dir; i >= 0 && i < len(s.cards); i += dir {
		if !s.cards[i].note && !s.cards[i].dim {
			s.genFocus = i
			return
		}
	}
}

func (s *settingsDialog) onThumb(x, y int) bool {
	u := s.generalScale()
	top, ht, ok := s.gs.thumb(int(24 * u))
	var r paintRect
	user32.NewProc("GetClientRect").Call(s.ctrl(prefsRows), uintptr(unsafe.Pointer(&r)))
	return ok && x >= int(r.right)-int(12*u) && y >= top && y < top+ht
}

// generalListMessage handles the list control while a 通用 page is shown.
func (s *settingsDialog) generalListMessage(h uintptr, msg uint32, w, l uintptr) (uintptr, bool) {
	x, y := int(int16(l)), int(int16(l>>16))
	u := s.generalScale()
	switch msg {
	case 0x14: // WM_ERASEBKGND
		return 1, true
	case 0xf: // WM_PAINT
		s.paintGeneralList(h)
		return 0, true
	case 0x5: // WM_SIZE
		s.generalRelayout(h)
		return 0, false
	case 0x20a: // WM_MOUSEWHEEL
		if s.gs.wheel(int(int16(w>>16)), u) {
			s.generalAnimate(h)
		}
		return 0, true
	case 0x113: // WM_TIMER
		if w != generalScrollTimer {
			return 0, false
		}
		if !s.gs.step() {
			user32.NewProc("KillTimer").Call(h, generalScrollTimer)
		}
		user32.NewProc("InvalidateRect").Call(h, 0, 0)
		return 0, true
	case 0x200: // WM_MOUSEMOVE
		if s.gs.drag {
			s.gs.dragTo(y, int(24*u))
			user32.NewProc("InvalidateRect").Call(h, 0, 0)
			return 0, true
		}
		i := s.gs.hit(y)
		if i >= 0 && (s.cards[i].note || s.onThumb(x, y)) {
			i = -1
		}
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
		return 0, true
	case 0x2a3: // WM_MOUSELEAVE
		s.hoverRow, s.pressedRow = 0, 0
		user32.NewProc("InvalidateRect").Call(h, 0, 0)
		return 0, true
	case 0x201, 0x203: // WM_LBUTTONDOWN, WM_LBUTTONDBLCLK
		user32.NewProc("SetFocus").Call(h)
		if s.onThumb(x, y) {
			s.gs.drag, s.gs.dragY, s.gs.dragFrom = true, y, s.gs.offset
			user32.NewProc("SetCapture").Call(h)
			user32.NewProc("InvalidateRect").Call(h, 0, 0)
			return 0, true
		}
		s.pressedRow = 0
		if i := s.gs.hit(y); i >= 0 && !s.cards[i].note {
			s.pressedRow = i + 1
			if !s.cards[i].dim {
				s.genFocus = i
			}
		}
		user32.NewProc("InvalidateRect").Call(h, 0, 0)
		return 0, true
	case 0x202: // WM_LBUTTONUP
		if s.gs.drag {
			s.gs.drag = false
			user32.NewProc("ReleaseCapture").Call()
			user32.NewProc("InvalidateRect").Call(h, 0, 0)
			return 0, true
		}
		pressed := s.pressedRow
		s.pressedRow = 0
		if i := s.gs.hit(y); i >= 0 && pressed == i+1 && !s.busy && s.current() {
			s.busy = true
			s.actGeneral(i)
			s.busy = false
		}
		return 0, true
	case 0x215: // WM_CAPTURECHANGED
		if s.gs.drag {
			s.gs.drag = false
			user32.NewProc("InvalidateRect").Call(h, 0, 0)
		}
		return 0, false
	case 0x87: // WM_GETDLGCODE: arrows and characters, Tab stays with the dialog
		return 0x81, true
	case 0x7, 0x8: // WM_SETFOCUS, WM_KILLFOCUS
		user32.NewProc("InvalidateRect").Call(h, 0, 0)
		return 0, false
	case 0x100: // WM_KEYDOWN
		move := false
		switch w {
		case 0x26: // up
			s.generalFocusMove(-1)
			move = true
		case 0x28: // down
			s.generalFocusMove(1)
			move = true
		case 0x21: // page up
			if s.gs.scrollBy(-float64(s.gs.view) * 0.9) {
				s.generalAnimate(h)
			}
		case 0x22: // page down
			if s.gs.scrollBy(float64(s.gs.view) * 0.9) {
				s.generalAnimate(h)
			}
		case 0x24: // home
			if s.gs.scrollBy(-s.gs.max()) {
				s.generalAnimate(h)
			}
		case 0x23: // end
			if s.gs.scrollBy(s.gs.max()) {
				s.generalAnimate(h)
			}
		case 0x20, 0x0d: // space, enter
			if i := s.genFocus; i >= 0 && i < len(s.cards) && !s.busy && s.current() {
				s.busy = true
				s.actGeneral(i)
				s.busy = false
			}
			return 0, true
		default:
			return 0, false
		}
		if move {
			s.gs.ensure(s.genFocus)
			s.generalAnimate(h)
		}
		return 0, true
	case 0x102: // WM_CHAR: no type-ahead selection
		return 0, true
	}
	return 0, false
}
