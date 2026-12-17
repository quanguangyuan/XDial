package main

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

var gdi = windows.NewLazySystemDLL("gdi32.dll")
var fonts = map[int]uintptr{}

type paintRect struct{ left, top, right, bottom int32 }
type drawItem struct {
	kind, id, item, action, state uint32
	hwnd, dc                      uintptr
	rect                          paintRect
	data                          uintptr
}

func boolWord(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}
func font(height int) uintptr {
	if f := fonts[height]; f != 0 {
		return f
	}
	name, _ := windows.UTF16PtrFromString("Microsoft YaHei UI")
	weight := uintptr(400)
	if height > 20 {
		weight = 600
	}
	f, _, _ := gdi.NewProc("CreateFontW").Call(uintptr(-height), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(name)))
	fonts[height] = f
	return f
}
func setUIFont(hwnd windows.Handle, height int) {
	user32.NewProc("SendMessageW").Call(uintptr(hwnd), 0x30, font(height), 1)
}
func ink(dc uintptr, color uintptr) {
	gdi.NewProc("SetDCBrushColor").Call(dc, color)
	gdi.NewProc("SetDCPenColor").Call(dc, color)
}
func dot(dc uintptr, x, y, r int, color uintptr) {
	ink(dc, color)
	gdi.NewProc("Ellipse").Call(dc, uintptr(x-r), uintptr(y-r), uintptr(x+r), uintptr(y+r))
}
func stroke(dc uintptr, x, y, ex, ey, width int, color uintptr) {
	pen, _, _ := gdi.NewProc("CreatePen").Call(0, uintptr(width), color)
	old, _, _ := gdi.NewProc("SelectObject").Call(dc, pen)
	gdi.NewProc("MoveToEx").Call(dc, uintptr(x), uintptr(y), 0)
	gdi.NewProc("LineTo").Call(dc, uintptr(ex), uintptr(ey))
	gdi.NewProc("SelectObject").Call(dc, old)
	gdi.NewProc("DeleteObject").Call(pen)
}
func caption(dc uintptr, r paintRect, label string, color uintptr, flags uintptr) {
	s, err := windows.UTF16PtrFromString(label)
	if err != nil {
		return
	}
	gdi.NewProc("SetTextColor").Call(dc, color)
	gdi.NewProc("SelectObject").Call(dc, font(16))
	user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(s)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|0x20|0x4|0x800|0x8000)
}
func drawControl(param uintptr) bool {
	if param == 0 {
		return false
	}
	item := readDrawItem(param)
	if item.id != idDial && (item.id < idScene || item.id >= idScene+6) {
		return false
	}
	dc := item.dc
	saved, _, _ := gdi.NewProc("SaveDC").Call(dc)
	defer gdi.NewProc("RestoreDC").Call(dc, saved)
	for _, obj := range []uintptr{18, 19} {
		handle, _, _ := gdi.NewProc("GetStockObject").Call(obj)
		gdi.NewProc("SelectObject").Call(dc, handle)
	}
	gdi.NewProc("SetBkMode").Call(dc, 1)
	const white = 0xffffff
	const slate = 0x69594e
	const dark = 0x493b32
	logicalW := int32(328)
	logicalH := int32(35)
	if item.id == idDial {
		logicalW = 152
		logicalH = 154
	}
	gdi.NewProc("SetMapMode").Call(dc, 8)
	gdi.NewProc("SetWindowExtEx").Call(dc, uintptr(logicalW), uintptr(logicalH), 0)
	gdi.NewProc("SetViewportExtEx").Call(dc, uintptr(item.rect.right), uintptr(item.rect.bottom), 0)
	item.rect.right = logicalW
	item.rect.bottom = logicalH
	ink(dc, white)
	if item.id == idDial {
		ink(dc, bannerColor)
	}
	gdi.NewProc("Rectangle").Call(dc, 0, 0, uintptr(item.rect.right), uintptr(item.rect.bottom))
	if item.id == idDial {
		color := uintptr(slate)
		if item.state&1 != 0 {
			color = dark
		}
		dot(dc, 76, 76, 69, color)
		for _, p := range [6][2]int{{76, 32}, {114, 54}, {114, 98}, {76, 120}, {38, 98}, {38, 54}} {
			dot(dc, p[0], p[1], 9, bannerColor)
		}
		stroke(dc, 118, 118, 134, 134, 10, 0xafac9c)
		caption(dc, paintRect{45, 62, 107, 90}, desktop.drawn.ActionText(), white, 1)
	} else {
		index := desktop.page*6 + int(item.id-idScene)
		if index >= len(desktop.drawn.Scenarios) {
			return true
		}
		scene := desktop.drawn.Scenarios[index]
		border := uintptr(0xd9d4d0)
		if scene.Active {
			border = slate
		}
		gdi.NewProc("SetDCPenColor").Call(dc, border)
		gdi.NewProc("RoundRect").Call(dc, 0, 0, uintptr(item.rect.right), uintptr(item.rect.bottom), 8, 8)
		dot(dc, 22, 17, 9, border)
		dot(dc, 22, 17, 8, white)
		if scene.Active {
			stroke(dc, 17, 17, 21, 21, 2, slate)
			stroke(dc, 21, 21, 27, 13, 2, slate)
		}
		caption(dc, paintRect{44, 0, item.rect.right - 12, item.rect.bottom}, scene.Name, dark, 0)
	}
	if item.state&16 != 0 {
		r := item.rect
		user32.NewProc("DrawFocusRect").Call(dc, uintptr(unsafe.Pointer(&r)))
	}
	return true
}

var copyDrawItem = windows.NewLazySystemDLL("kernel32.dll").NewProc("RtlMoveMemory")

func readDrawItem(p uintptr) drawItem {
	var item drawItem
	copyDrawItem.Call(uintptr(unsafe.Pointer(&item)), p, unsafe.Sizeof(item))
	return item
}
