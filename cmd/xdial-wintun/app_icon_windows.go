package main

import "sync"

// The Mac app icon is embedded as icon resource 1 (rsrc_windows_*.syso, made
// from macos/AppIcon.icns). Explorer, shortcuts and 已安装的应用 read it from
// the executable; windows of the tray thread get it for the title bar and
// the taskbar button.
var appIcons = sync.OnceValues(func() (big, small uintptr) {
	module, _, _ := uiKernel32.NewProc("GetModuleHandleW").Call(0)
	load := func(metric uintptr) uintptr {
		size, _, _ := user32.NewProc("GetSystemMetrics").Call(metric)
		h, _, _ := user32.NewProc("LoadImageW").Call(module, 1, 1, size, size, 0) // IMAGE_ICON, LR_DEFAULTCOLOR
		return h
	}
	return load(11), load(49) // SM_CXICON, SM_CXSMICON
})

// setAppIcon gives a top-level window with a caption the app icon unless it
// already has one.
func setAppIcon(hwnd uintptr) {
	style, _, _ := user32.NewProc("GetWindowLongW").Call(hwnd, ^uintptr(15)) // GWL_STYLE
	if style&0x00c00000 != 0x00c00000 || style&0x40000000 != 0 {             // WS_CAPTION, not WS_CHILD
		return
	}
	if has, _, _ := user32.NewProc("SendMessageW").Call(hwnd, 0x7f, 1, 0); has != 0 { // WM_GETICON ICON_BIG
		return
	}
	big, small := appIcons()
	if big != 0 {
		user32.NewProc("SendMessageW").Call(hwnd, 0x80, 1, big) // WM_SETICON ICON_BIG
	}
	if small != 0 {
		user32.NewProc("SendMessageW").Call(hwnd, 0x80, 0, small)
	}
}
