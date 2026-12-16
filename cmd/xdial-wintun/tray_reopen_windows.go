package main

import "unsafe"

const (
	reopenMessage = 0x8002 // WM_APP + 2. No parameters or user data.
	reopenShown   = 1
	reopenBusy    = 2
)

// Ask the existing UI thread to show its panel. A posted message alone cannot
// distinguish success from an unresponsive instance or an open modal dialog.
func requestTrayPanel(class string) error {
	if class == "" {
		return errTrayInstance
	}
	hwnd, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(wide(class))), 0)
	if hwnd == 0 {
		return errTrayInstance
	}
	var reply uintptr
	// SMTO_BLOCK | SMTO_ABORTIFHUNG | SMTO_ERRORONEXIT
	ok, _, _ := user32.NewProc("SendMessageTimeoutW").Call(hwnd, reopenMessage, 0, 0, 0x23, 1500, uintptr(unsafe.Pointer(&reply)))
	if ok != 0 {
		switch reply {
		case reopenShown:
			return nil
		case reopenBusy:
			return errTrayBusy
		}
	}
	return errTrayInstance
}

func reopenPanel(hwnd uintptr, show func() bool) uintptr {
	if !tray.reopen || hwnd == 0 || hwnd != tray.hwnd {
		return 0
	}
	if tray.quitting || tray.menu || formDraft != nil || sizing {
		return reopenBusy
	}
	if enabled, _, _ := user32.NewProc("IsWindowEnabled").Call(hwnd); enabled == 0 {
		return reopenBusy
	}
	tray.reopen = false
	defer func() { tray.reopen = true }()
	if show() {
		return reopenShown
	}
	return 0
}
