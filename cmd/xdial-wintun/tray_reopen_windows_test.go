package main

import (
	"crypto/rand"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Use a unique hidden top-level window. Never contact an installed tray or
// display a panel on the test desktop.
func TestTrayShortcutWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	saved, draft := tray, formDraft
	defer func() { tray, formDraft = saved, draft }()
	class := shortcutClass(rand.Text())
	if requestTrayPanel("") != errTrayInstance || requestTrayPanel(class) != errTrayInstance {
		t.Fatal("missing window acknowledged")
	}
	var ack bool
	var calls int
	proc := windows.NewCallback(func(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
		if msg == reopenMessage {
			if w != 0 || l != 0 {
				return 0
			}
			return reopenPanel(hwnd, func() bool {
				calls++
				return ack
			})
		}
		result, _, _ := user32.NewProc("DefWindowProcW").Call(hwnd, uintptr(msg), w, l)
		return result
	})
	wc := wndClassEx{WndProc: proc, ClassName: wide(class)}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if atom, _, err := user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		t.Fatal(err)
	}
	defer user32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(wc.ClassName)), 0)
	h, _, err := user32.NewProc("CreateWindowExW").Call(0x80, uintptr(unsafe.Pointer(wc.ClassName)), 0, 0x80000000, 0, 0, 1, 1, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer user32.NewProc("DestroyWindow").Call(h)
	tray.hwnd = h
	tray.phase = trayOnline
	tray.reopen = false
	if requestTrayPanel(class) != errTrayInstance {
		t.Fatal("isolated window acknowledged")
	}
	tray.reopen = true
	if trayProc(h, reopenMessage, 1, 0) != 0 || trayProc(h, reopenMessage, 0, 1) != 0 {
		t.Fatal("accepted parameters")
	}
	tray.menu = true
	if requestTrayPanel(class) != errTrayBusy {
		t.Fatal("menu interrupted")
	}
	tray.menu = false
	formDraft = []formField{{}}
	if requestTrayPanel(class) != errTrayBusy || len(formDraft) != 1 {
		t.Fatal("draft interrupted")
	}
	formDraft = nil
	tray.quitting = true
	if requestTrayPanel(class) != errTrayBusy {
		t.Fatal("exit interrupted")
	}
	tray.quitting = false
	user32.NewProc("EnableWindow").Call(h, 0)
	if requestTrayPanel(class) != errTrayBusy {
		t.Fatal("disabled owner interrupted")
	}
	if calls != 0 {
		t.Fatal("busy window tried to reopen")
	}
	user32.NewProc("EnableWindow").Call(h, 1)
	if requestTrayPanel(class) != errTrayInstance {
		t.Fatal("invisible panel reported success")
	}
	ack = true
	for range 2 {
		if err := requestTrayPanel(class); err != nil {
			t.Fatal(err)
		}
	}
	if requestTrayPanel(class+"-other") != errTrayInstance || calls != 3 || visible() || tray.phase != trayOnline || tray.session != saved.session {
		t.Fatal("unexpected side effects")
	}
}
