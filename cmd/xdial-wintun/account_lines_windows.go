package main

import "unsafe"

func (d *loginDialog) initLines() bool {
	if len(d.lines) == 0 {
		return true
	}
	ui := settingsDialog{hwnd: d.hwnd}
	selected := -1
	for i, row := range d.lines {
		if row.selection == d.selection {
			selected = i
		}
		idx, _, _ := user32.NewProc("SendDlgItemMessageW").Call(d.hwnd, loginLine, 0x143, 0, uintptr(unsafe.Pointer(wide(row.label))))
		if int(int32(idx)) != i {
			return false
		}
	}
	return selected >= 0 && ui.send(loginLine, 0x14e, uintptr(selected), 0) == selected
}

func (d *loginDialog) chooseLine() {
	if d.finished || d.pending != nil || d.child != nil || d.system != nil || d.stopped != nil || d.closing || len(d.lines) == 0 {
		return
	}
	ui := settingsDialog{hwnd: d.hwnd}
	idx := ui.send(loginLine, 0x147, 0, 0)
	if idx < 0 || idx >= len(d.lines) {
		return
	}
	next := d.lines[idx].selection
	if next == d.selection {
		return
	}
	// Never redirect an existing login draft, even for two lines with the same endpoint.
	ui.label(loginUser, "")
	ui.label(loginPassword, "")
	ui.send(loginReveal, 0xf1, 0, 0)        // BM_SETCHECK
	ui.send(loginPassword, 0xcc, 0x25cf, 0) // EM_SETPASSWORDCHAR
	d.selection = next
	ui.enable(loginSceneVPN, next.server != "" && !next.temporary)
	d.server = next.server
	var locked uintptr
	if d.server != "" {
		locked = 1
	}
	ui.send(loginServer, 0xcf, locked, 0) // EM_SETREADONLY
	ui.label(loginServer, d.server)
	switch {
	case next.temporary:
		ui.label(loginStatus, "仅本次使用此线路，已清空账号和密码。普通浏览器请点“系统 VPN”。")
	case next.server != "":
		ui.label(loginStatus, "已恢复当前场景的网关，请重新输入账号和密码。")
	default:
		ui.label(loginStatus, "请手动输入可信服务器。普通浏览器请点“系统 VPN”，在授权后填写。")
	}
}

// Recheck the displayed row and the on-disk revision before either login
// path may use a saved endpoint. Never fall back to another line on change.
func (d *loginDialog) lineCurrent() bool {
	if len(d.lines) > 0 {
		ui := settingsDialog{hwnd: d.hwnd}
		i := ui.send(loginLine, 0x147, 0, 0)
		if i < 0 || i >= len(d.lines) || d.lines[i].selection != d.selection {
			return false
		}
	}
	if d.selection.server == "" {
		return true
	}
	if d.server != d.selection.server {
		return false
	}
	if _, err := d.selection.review(tray.catalog, previewOnly()); err != nil {
		return false
	}
	lib, err := currentLibrary()
	return err == nil && tray.catalog.checkSnapshot(lib) == nil
}
