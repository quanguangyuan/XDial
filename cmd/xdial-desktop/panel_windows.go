package main

import (
	"golang.org/x/sys/windows"
	"time"
	"unsafe"
)

const bannerColor = 0x382e28

var modalDepth int
var lastDismiss time.Time
var panelDPI int32 = 96
var sizing bool
var brushHandle uintptr
var bounds = map[windows.Handle]paintRect{}

func rememberControl(h windows.Handle, x, y, w, height int32) { bounds[h] = paintRect{x, y, w, height} }
func enablePanelDPI() {
	p := user32.NewProc("SetThreadDpiAwarenessContext")
	if p.Find() == nil {
		p.Call(^uintptr(3))
	}
}
func scaled(v, d int32) int32 { return (v*d + 48) / 96 }
func panelVisible() bool {
	v, _, _ := user32.NewProc("IsWindowVisible").Call(uintptr(desktop.hwnd))
	return v != 0
}
func hidePanel() { procShowWindow.Call(uintptr(desktop.hwnd), 0) }
func dismissPanel() {
	var pt point
	procCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	rect, ok := iconRect()
	if ok && pt.X >= rect.left && pt.X < rect.right && pt.Y >= rect.top && pt.Y < rect.bottom {
		lastDismiss = time.Now()
	}
	hidePanel()
}
func togglePanel() {
	if panelVisible() {
		hidePanel()
		return
	}
	if time.Since(lastDismiss) < 400*time.Millisecond {
		lastDismiss = time.Time{}
		return
	}
	showWindow()
}
func iconRect() (paintRect, bool) {
	var id struct {
		size uint32
		hwnd windows.Handle
		id   uint32
		guid windows.GUID
	}
	id.size = uint32(unsafe.Sizeof(id))
	id.hwnd = desktop.hwnd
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
func layoutPanel() {
	if sizing {
		return
	}
	sizing = true
	defer func() { sizing = false }()
	anchor, ok := iconRect()
	var cursor point
	procCursorPos.Call(uintptr(unsafe.Pointer(&cursor)))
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
	panelDPI = int32(dx)
	px := func(v int32) int32 { return scaled(v, panelDPI) }
	height := int32(423 + extraHeight())
	r := positionPanel(anchor, mi.work, px(360), px(height), px(7))
	if overflow { // Leave the notification icon clickable while keeping the panel at the taskbar edge.
		width := r.right - r.left
		x := anchor.left - px(7) - width
		if x < mi.work.left {
			x = anchor.right + px(7)
		}
		r.left = max(mi.work.left, min(x, mi.work.right-width))
		r.right = r.left + width
	}
	h := uintptr(desktop.hwnd)
	user32.NewProc("SetWindowPos").Call(h, ^uintptr(0), uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0x10)
	reg, _, _ := gdi.NewProc("CreateRoundRectRgn").Call(0, 0, uintptr(r.right-r.left+1), uintptr(r.bottom-r.top+1), uintptr(px(34)), uintptr(px(34)))
	if reg != 0 {
		v, _, _ := user32.NewProc("SetWindowRgn").Call(h, reg, 1)
		if v == 0 {
			gdi.NewProc("DeleteObject").Call(reg)
		}
	}
	for child, b := range bounds {
		user32.NewProc("MoveWindow").Call(uintptr(child), uintptr(px(b.left)), uintptr(px(b.top)), uintptr(px(b.right)), uintptr(px(b.bottom)), 1)
		size := int32(14)
		if child == desktop.status || b.top == 12 {
			size = 19
		}
		setUIFont(child, int(px(size)))
	}
	user32.NewProc("InvalidateRect").Call(h, 0, 1)
}
func bannerBrush() uintptr {
	if brushHandle == 0 {
		brushHandle, _, _ = gdi.NewProc("CreateSolidBrush").Call(bannerColor)
	}
	return brushHandle
}
func paintPanel(hwnd, dc uintptr) {
	drawV7(dc, 0, paintRect{0, 0, 360, int32(423 + extraHeight())}, false)
}
