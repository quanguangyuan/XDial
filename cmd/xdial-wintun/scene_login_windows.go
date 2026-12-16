package main

import "fmt"

func (s *settingsDialog) canOpenSettingsLogin(sel settingsSelection) bool {
	if s.page != sel.page || !s.current() || !tray.canStart() || trayBuild != "1" ||
		tray.menu || loginWindow != nil || formDraft != nil || s.check != nil || previewOnly() || tray.previewLocked {
		return false
	}
	switch sel.page {
	case settingsScenes:
		return tray.catalog.sceneLoginSelection(sel.row, false).server != ""
	case settingsLines:
		return tray.catalog.accountSelection(sel.row, false).server != ""
	}
	return false
}

func (s *settingsDialog) openSettingsLogin(selected settingsSelection) {
	lib, err := currentLibrary()
	if err != nil {
		showError(errLibrary)
		return
	}
	var review settingsLoginReview
	switch selected.page {
	case settingsScenes:
		review, err = tray.catalog.reviewSceneLogin(selected.row, lib)
	case settingsLines:
		review, err = tray.catalog.reviewLineLogin(selected.row, lib)
	default:
		return
	}
	if err != nil {
		showError(err)
		return
	}
	if sel, ok := s.selection(); !ok || sel != selected || !s.canOpenSettingsLogin(sel) {
		return
	}
	d := review.dialog()
	d.showFromTray()
}

func (d *loginDialog) checkedSettingsScene(library func() (string, error)) (sceneComparison, error) {
	if settingsWindow == nil || d.settingsEntry == nil || !d.settingsEntry.permits(d.selection, true) || previewOnly() || tray.previewLocked {
		return sceneComparison{}, errChanged
	}
	sel, ok := settingsWindow.selection()
	if !ok || sel.page != settingsScenes {
		return sceneComparison{}, errChanged
	}
	ui := settingsDialog{hwnd: d.hwnd}
	if server, ok := formText(ui.ctrl(loginServer)); !ok || server != d.selection.server {
		return sceneComparison{}, errChanged
	}
	lib, err := library()
	if err != nil {
		return sceneComparison{}, errLibrary
	}
	return d.settingsEntry.checkedScene(tray.catalog, sel.row, lib)
}

func (r *settingsLoginReview) dialog() loginDialog {
	return loginDialog{selection: r.selection, server: r.selection.server, settingsEntry: r}
}

func (r *settingsLoginReview) allowsCommand(id uintptr) bool {
	return id == formCancel || (r.page == settingsLines && id == loginSystem) ||
		(r.page == settingsScenes && (id == loginSceneVPN || id == loginSceneCheck))
}

// Only the authorized system worker owns the username/password fields.
func (r *settingsLoginReview) template() []uint16 {
	const tab = 0x10000
	scoped := r.page == settingsScenes
	if !r.permits(r.selection, scoped) {
		return nil
	}
	title, detail, serverTitle := "按线路连接系统 VPN", "仅本次使用所选线路 · 不更改场景", "VPN 网关 · 网关范围"
	hint := "不应用场景规则。网关未下发分流时可能接入全部私有 IPv4 网段。请在 Windows 授权后输入账号密码。"
	action := uint16(loginSystem)
	if scoped {
		title, detail, serverTitle = "按当前场景连接系统 VPN", r.scene, fmt.Sprintf("VPN 网关 · %d 个候选私网段", r.count)
		hint = "仅接入场景和网关共同允许的私网。请先核对网段，确认 Windows 授权后再输入账号和密码。"
		if r.once {
			title = "仅本次按所选场景连接"
			hint = "不更改当前场景和自动选择。仅接入所选场景与网关共同允许的私网。请先核对网段。"
		}
		action = loginSceneVPN
	}
	b := newDialogTemplate("XDial · 系统 VPN", 292, 201)
	b.item(0x82, loginHeading, 0x80, 14, 10, 264, 20, title)
	b.item(0x82, loginElapsed, 0x4080, 14, 37, 264, 15, detail)
	b.item(0x82, loginTraffic, 0x4080, 14, 55, 264, 15, r.line)
	b.item(0x82, loginServerTitle, 0x80, 14, 76, 264, 14, serverTitle)
	b.item(0x81, loginServer, tab|0x800880, 14, 92, 264, 19, r.selection.server)
	b.item(0x82, loginStatus, 0x80, 14, 121, 264, 39, hint)
	if scoped {
		b.item(0x80, loginSceneCheck, tab, 14, 168, 78, 20, "检查网段…")
	}
	b.item(0x80, loginReturn, tab, 14, 168, 86, 20, "返回系统 VPN")
	b.item(0x80, formCancel, tab|1, 106, 168, 62, 20, "返回设置")
	b.item(0x80, action, tab, 174, 168, 104, 20, "确认并继续…")
	return b.template()
}
