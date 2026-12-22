package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"math"

	"strings"
	"time"
	"unsafe"
)

var gdi = windows.NewLazySystemDLL("gdi32.dll")

type paintRect struct{ left, top, right, bottom int32 }

func (s *surface) flush() { s.flushAt(0, 0) }

// flushAt copies the rendered pixels into s.dc at (x, y). The pixels go into
// a 32-bit DIB section we own and reach the target with BitBlt, the same path
// as the final copy to the window. SetDIBitsToDevice into a device-dependent
// memory bitmap failed on some display drivers: the panel stayed black and
// only the GDI text drawn afterwards appeared.
func (s *surface) flushAt(x, y int32) {
	if s.w <= 0 || s.h <= 0 || len(s.pix) < s.w*s.h {
		return
	}
	header := struct {
		Size          uint32
		Width, Height int32
		Planes, Bits  uint16
		Rest          [6]uint32
	}{40, int32(s.w), -int32(s.h), 1, 32, [6]uint32{}}
	var bits unsafe.Pointer
	section, _, _ := gdi.NewProc("CreateDIBSection").Call(s.dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if section != 0 && bits != nil {
		defer gdi.NewProc("DeleteObject").Call(section)
		copy(unsafe.Slice((*uint32)(bits), s.w*s.h), s.pix[:s.w*s.h])
		if src, _, _ := gdi.NewProc("CreateCompatibleDC").Call(s.dc); src != 0 {
			defer gdi.NewProc("DeleteDC").Call(src)
			old, _, _ := gdi.NewProc("SelectObject").Call(src, section)
			defer gdi.NewProc("SelectObject").Call(src, old)
			if r, _, _ := gdi.NewProc("BitBlt").Call(s.dc, uintptr(x), uintptr(y), uintptr(s.w), uintptr(s.h), src, 0, 0, 0xcc0020); r != 0 {
				return
			}
		}
	}
	gdi.NewProc("SetDIBitsToDevice").Call(s.dc, uintptr(x), uintptr(y), uintptr(s.w), uintptr(s.h), 0, 0, 0, uintptr(s.h), uintptr(unsafe.Pointer(&s.pix[0])), uintptr(unsafe.Pointer(&header)), 0)
}

var typefaces = map[[3]int]uintptr{}

func (s *surface) text(x, y, w, h, size, weight int, color uint32, label string) {
	if label == "" {
		return
	}
	label = uiText(label)
	height := int(math.Round(float64(size) * s.scale))
	family := "Microsoft YaHei UI"
	key := [3]int{height, weight, 0}
	var align uintptr
	if strings.HasSuffix(label, "B/s") {
		family = "Consolas"
		key[2] = 1
	} else if iconGlyph(label) {
		// A scene icon: one Segoe MDL2 Assets glyph, centered in its box.
		family = sceneIconFont
		key[2] = 2
		align = 1 // DT_CENTER
	}
	v := func(a float64) int32 { return int32(math.Round(a * s.scale)) }
	r := paintRect{v(float64(x) - s.ox), v(float64(y) - s.oy), v(float64(x+w) - s.ox), v(float64(y+h) - s.oy)}
	face := fitFace(s.dc, key, family, label, r.right-r.left)
	old, _, _ := gdi.NewProc("SelectObject").Call(s.dc, face)
	defer gdi.NewProc("SelectObject").Call(s.dc, old)
	gdi.NewProc("SetBkMode").Call(s.dc, 1)
	gdi.NewProc("SetTextColor").Call(s.dc, uintptr((color&255)<<16|color&0xff00|color>>16))
	p, err := windows.UTF16PtrFromString(label)
	if err == nil {
		user32.NewProc("DrawTextW").Call(s.dc, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x20|4|0x800|0x8000|align)
	}
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       windows.Handle
	Cursor     windows.Handle
	Background windows.Handle
	MenuName   *uint16
	ClassName  *uint16
	IconSm     windows.Handle
}

type point struct{ X, Y int32 }

type msg struct {
	HWND    windows.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Point   point
}

type notifyIcon struct {
	Size             uint32
	Wnd              windows.Handle
	ID               uint32
	Flags            uint32
	Callback         uint32
	Icon             windows.Handle
	Tip              [128]uint16
	State, StateMask uint32
	Info             [256]uint16
	Timeout          uint32
	InfoTitle        [64]uint16
	InfoFlags        uint32
	Guid             windows.GUID
	Balloon          windows.Handle
}

func iconRect() (paintRect, bool) {
	var id struct {
		size uint32
		hwnd windows.Handle
		id   uint32
		guid windows.GUID
	}
	id.size = uint32(unsafe.Sizeof(id))
	id.hwnd = windows.Handle(tray.hwnd)
	id.id = 1
	var rect paintRect
	result, _, _ := shell32.NewProc("Shell_NotifyIconGetRect").Call(uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&rect)))
	return rect, result == 0 && rect.right > rect.left && rect.bottom > rect.top
}
func positionPanel(icon, work paintRect, w, h, gap int32) paintRect {
	x := (icon.left + icon.right - w) / 2
	y := icon.top - gap - h
	if icon.bottom <= work.top {
		y = icon.bottom + gap
	} else if icon.right <= work.left {
		x = icon.right + gap
		y = (icon.top + icon.bottom - h) / 2
	} else if icon.left >= work.right {
		x = icon.left - gap - w
		y = (icon.top + icon.bottom - h) / 2
	}
	w = min(w, work.right-work.left)
	h = min(h, work.bottom-work.top)
	x = max(work.left, min(x, work.right-w))
	y = max(work.top, min(y, work.bottom-h))
	return paintRect{x, y, x + w, y + h}
}

var sizing bool

func layoutPanel() {
	if sizing {
		return
	}
	sizing = true
	defer func() { sizing = false }()
	anchor, ok := iconRect()
	var cursor point
	user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&cursor)))
	if !ok {
		anchor = paintRect{cursor.X, cursor.Y, cursor.X + 1, cursor.Y + 1}
	}
	monitor, _, _ := user32.NewProc("MonitorFromRect").Call(uintptr(unsafe.Pointer(&anchor)), 2)
	var mi struct {
		size         uint32
		screen, work paintRect
		flags        uint32
	}
	mi.size = uint32(unsafe.Sizeof(mi))
	res, _, _ := user32.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&mi)))
	if res == 0 {
		return
	}
	overflow := ok && anchor.top >= mi.work.top && anchor.bottom < mi.work.bottom && anchor.left >= mi.work.left && anchor.right <= mi.work.right
	if !ok || overflow {
		anchor.top = mi.work.bottom
		anchor.bottom = anchor.top + 1
	}
	var dx, dy uint32
	p := windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	if p.Find() == nil {
		p.Call(monitor, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy)))
	}
	if dx == 0 {
		dx = 96
	}
	tray.dpi = int32(dx)
	px := func(v int32) int32 { return (v*tray.dpi + 48) / 96 }
	height := int32(panelHeight)
	if homeMode() {
		height = int32(home.height(tray.catalog))
	}
	width := min(px(360), (mi.work.bottom-mi.work.top)*360/height)
	r := positionPanel(anchor, mi.work, width, width*height/360, px(7))
	if overflow { // Leave the notification icon clickable while keeping the panel at the taskbar edge.
		width := r.right - r.left
		x := anchor.left - px(7) - width
		if x < mi.work.left {
			x = anchor.right + px(7)
		}
		r.left = max(mi.work.left, min(x, mi.work.right-width))
		r.right = r.left + width
	}
	h := uintptr(tray.hwnd)
	user32.NewProc("SetWindowPos").Call(h, ^uintptr(0), uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0x10)
	reg, _, _ := gdi.NewProc("CreateRoundRectRgn").Call(0, 0, uintptr(r.right-r.left+1), uintptr(r.bottom-r.top+1), uintptr(px(34)), uintptr(px(34)))
	if reg != 0 {
		v, _, _ := user32.NewProc("SetWindowRgn").Call(h, reg, 1)
		if v == 0 {
			gdi.NewProc("DeleteObject").Call(reg)
		}
	}
}
func drawPanel(hwnd uintptr, view trayView, title, hint, addr, link string) {
	var ps struct {
		dc              uintptr
		erase           int32
		bounds          paintRect
		restore, update int32
		reserved        [32]byte
	}
	dc, _, _ := user32.NewProc("BeginPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	defer user32.NewProc("EndPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	var r paintRect
	user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := int(r.right), int(r.bottom)
	if w <= 0 || h <= 0 || w > 3000 || h > 3000 {
		return
	}
	mem, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
	if mem == 0 {
		return
	}
	defer gdi.NewProc("DeleteDC").Call(mem)
	bmp, _, _ := gdi.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(w), uintptr(h))
	if bmp == 0 {
		return
	}
	defer gdi.NewProc("DeleteObject").Call(bmp)
	old, _, _ := gdi.NewProc("SelectObject").Call(mem, bmp)
	defer gdi.NewProc("SelectObject").Call(mem, old)
	s := surface{w: w, h: h, scale: float64(w) / panelWidth, pix: make([]uint32, w*h), dc: mem}
	if previewOnly() {
		addr = "示例配置 · 不会联网"
		link = "打开本机配置库与连接设置…"
		if tray.previewLocked {
			link = "离线预览 · 修改将在退出后丢弃"
		}
	} else if !tray.options.target.IsValid() {
		addr = "本机配置库"
		link = "设置连接出口和目标地址…"
	} else {
		link = fmt.Sprintf("连接设置   ·   接口 %d   ·   单目标模式", tray.options.uplink)
	}
	status := ""
	if tray.catalog.automatic && (view.phase == trayIdle || view.phase == trayOnline) {
		status = automaticStatus()
	}
	cards := tray.catalog.cards(status)
	var meter *trafficMeter
	if !previewOnly() {
		meter = &tray.traffic
	}
	var labels []panelText
	if homeMode() {
		labels = s.drawHome(view, title, hint, status)
	} else {
		labels = append(s.panel(view.phase, title, hint, addr, link, meter, time.Now()), cards...)
	}
	s.flush()
	for _, v := range labels {
		s.text(v.x, v.y, v.w, v.h, v.size, v.weight, v.color, v.label)
	}
	gdi.NewProc("BitBlt").Call(dc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, 0xcc0020)
}

// Use the same six-hole silhouette at notification-area scale.
func dialIcon(on bool) uintptr {
	const n = 32
	var mask [n * n / 8]byte
	var pix [n * n]uint32
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx, dy := float64(x)-15.5, float64(y)-15.5
			opaque := math.Hypot(dx, dy) < 15
			for i := 0; i < 6; i++ {
				angle := (-60 - float64(i)*46) * math.Pi / 180
				if math.Hypot(dx-10*math.Cos(angle), dy-10*math.Sin(angle)) < 2.35 {
					opaque = false
				}
			}
			if !opaque {
				mask[y*n/8+x/8] |= 128 >> uint(x%8)
				continue
			}
			c := uint32(0xff516c76)
			if on {
				c = 0xff258564
			}
			if math.Hypot(dx, dy) < 4 || math.Hypot(dx-7, dy-8) < 2.8 {
				c = 0xfff2faf8
			}
			pix[y*n+x] = c
		}
	}
	icon, _, _ := user32.NewProc("CreateIcon").Call(0, n, n, 1, 32, uintptr(unsafe.Pointer(&mask[0])), uintptr(unsafe.Pointer(&pix[0])))
	return icon
}

func cachedFace(key [3]int, family string) uintptr {
	height, weight := key[0], key[1]
	face := typefaces[key]
	if face == 0 {
		name, _ := windows.UTF16PtrFromString(family)
		face, _, _ = gdi.NewProc("CreateFontW").Call(uintptr(-height), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(name)))
		typefaces[key] = face
	}
	return face
}
