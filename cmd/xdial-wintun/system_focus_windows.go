package main

import "golang.org/x/sys/windows"

// A user gesture can request attention from this session's worker. Only the
// worker touches its own HWND. Never identify a login window by its caption.
func (s *traySession) requestFocus() bool {
	if s.focus == 0 || s.proc == 0 || s.stopped() {
		return false
	}
	// Windows may still restrict activation. Let the worker flash its taskbar
	// button in that case. No global foreground permission or input hooks.
	if pid, err := windows.GetProcessId(s.proc); err == nil && pid != 0 {
		user32.NewProc("AllowSetForegroundWindow").Call(uintptr(pid))
	}
	return windows.SetEvent(s.focus) == nil
}

func (s *traySession) takeFocus() bool {
	if s.focus == 0 {
		return false
	}
	result, err := windows.WaitForSingleObject(s.focus, 0)
	return err == nil && result == windows.WAIT_OBJECT_0
}

func (d *loginDialog) recall() {
	if d.check != nil && d.check.hwnd != 0 {
		foregroundDialog(d.check.hwnd)
		return
	}
	if !tray.quitting && !d.closing && d.finished && d.child != nil && d.child.requestFocus() {
		return
	}
	foregroundDialog(d.hwnd)
}

// The owner can be disabled by the confirmation MessageBox. Restrict popup
// traversal to the calling UI thread and never try to activate the UAC desktop.
func dialogTarget(hwnd uintptr) uintptr {
	for range 4 {
		if hwnd == 0 {
			return 0
		}
		thread, _, _ := user32.NewProc("GetWindowThreadProcessId").Call(hwnd, 0)
		if uint32(thread) != windows.GetCurrentThreadId() {
			return 0
		}
		if enabled, _, _ := user32.NewProc("IsWindowEnabled").Call(hwnd); enabled != 0 {
			return hwnd
		}
		popup, _, _ := user32.NewProc("GetWindow").Call(hwnd, 6) // GW_ENABLEDPOPUP
		if popup == hwnd {
			return 0
		}
		hwnd = popup
	}
	return 0
}

func foregroundDialog(hwnd uintptr) {
	target := dialogTarget(hwnd)
	if target == 0 {
		return
	}
	if visible, _, _ := user32.NewProc("IsWindowVisible").Call(target); visible == 0 {
		return
	}
	if iconic, _, _ := user32.NewProc("IsIconic").Call(target); iconic != 0 {
		user32.NewProc("ShowWindow").Call(target, 9) // SW_RESTORE
	}
	if ok, _, _ := user32.NewProc("SetForegroundWindow").Call(target); ok == 0 {
		user32.NewProc("FlashWindow").Call(target, 1)
	}
}
