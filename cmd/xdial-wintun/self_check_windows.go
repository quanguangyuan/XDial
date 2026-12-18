package main

// The actual GUI owns the hidden window, icons and mutex. Exercise native
// menu construction without showing a popup, sending input or opening a store.
func checkPreviewWindow() error {
	if !previewOnly() || !tray.previewLocked || tray.hwnd == 0 || visible() || tray.idleIcon == 0 || tray.onlineIcon == 0 || tray.session != (traySession{}) || len(tray.catalog.scenes) == 0 {
		return errPreflight
	}
	if !checkPreviewMenu() || visible() || tray.session != (traySession{}) {
		return errPreflight
	}
	return nil
}

func checkPreviewMenu() bool {
	checked := false
	latencyDemoMenu(func(items []menuItem) int {
		m := createTrayMenu(items)
		if m == 0 {
			return -1
		}
		count, _, _ := user32.NewProc("GetMenuItemCount").Call(m)
		ok, _, _ := user32.NewProc("DestroyMenu").Call(m)
		checked = ok != 0 && len(items) > 0 && int(count) == len(items)
		return -1
	}, nil)
	return checked
}
