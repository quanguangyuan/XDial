package main

import "fmt"

func (s *settingsDialog) canOpenSceneLogin(sel settingsSelection) bool {
	return sel.page == settingsScenes && s.current() && tray.canStart() && trayBuild == "1" &&
		!tray.menu && loginWindow == nil && formDraft == nil && s.check == nil &&
		tray.catalog.sceneLoginSelection(sel.row, previewOnly() || tray.previewLocked).server != ""
}

func (s *settingsDialog) openSceneLogin(row memberChoice) {
	lib, err := currentLibrary()
	if err != nil {
		showError(errLibrary)
		return
	}
	review, err := tray.catalog.reviewSceneLogin(row, lib)
	if err != nil {
		showError(err)
		return
	}
	sel, ok := s.selection()
	if !ok || !s.canOpenSceneLogin(sel) || sel.row.id != row.id || sel.row.ordinal != row.ordinal {
		return
	}
	d := review.dialog()
	d.showFromTray()
}

func (r *sceneLoginReview) dialog() loginDialog {
	return loginDialog{selection: r.selection, server: r.selection.server, sceneEntry: r}
}

// The same system worker as F1 owns the only username/password fields.
// Before consent, expose only the pinned gateway and the scene action.
func (r *sceneLoginReview) template() []uint16 {
	const tab = 0x10000
	b := newDialogTemplate("XDial · 系统 VPN", 292, 201)
	b.item(0x82, loginHeading, 0x80, 14, 10, 264, 20, "按当前场景连接系统 VPN")
	b.item(0x82, loginElapsed, 0x4080, 14, 37, 264, 15, r.scene)
	b.item(0x82, loginTraffic, 0x4080, 14, 55, 264, 15, r.line)
	b.item(0x82, loginServerTitle, 0x80, 14, 76, 264, 14, fmt.Sprintf("VPN 网关 · %d 个候选私网段", r.count))
	b.item(0x81, loginServer, tab|0x800880, 14, 92, 264, 19, r.selection.server)
	b.item(0x82, loginStatus, 0x80, 14, 121, 264, 39, "仅接入场景和网关共同允许的私网。请先核对网段，确认 Windows 授权后再输入账号和密码。")
	b.item(0x80, loginSceneCheck, tab, 14, 168, 78, 20, "检查网段…")
	b.item(0x80, loginReturn, tab, 14, 168, 86, 20, "返回系统 VPN")
	b.item(0x80, formCancel, tab|1, 106, 168, 62, 20, "返回设置")
	b.item(0x80, loginSceneVPN, tab, 174, 168, 104, 20, "确认并继续…")
	return b.template()
}
