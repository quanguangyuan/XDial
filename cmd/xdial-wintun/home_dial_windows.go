package main

import (
	"crypto/rand"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"time"
)

// Only the standard desktop launch replaces the offline preview and legacy
// single-host lab dial. Never create a library or open a vault for self-check.
func homeMode() bool {
	return trayBuild == "1" && !tray.previewLocked && !previewOnly() && !tray.options.target.IsValid()
}
func homeSelection() systemSelection {
	sel := tray.catalog.systemSelection(false)
	if sel.server == "" && employeeProfile != "" {
		for i, l := range tray.catalog.lines {
			if l.usable() && validVPNServer(l.server) {
				return tray.catalog.accountSelection(memberChoice{id: l.id, ordinal: i + 1}, false)
			}
		}
	}
	return sel
}
func (s systemSelection) slot() string { return accountSlot(editionName(), s) }
func homeDial() {
	if tray.menu || tray.quitting || loginWindow != nil || settingsWindow != nil || formDraft != nil {
		return
	}
	if tray.homeSession {
		stopTray()
		return
	}
	if !tray.canStart() {
		return
	}
	sel := homeSelection()
	if sel.temporary || (sel.server == "" && (employeeProfile != "" || tray.catalog.scene(tray.catalog.active).vpnID != "")) {
		message("XDial", "当前场景没有可用的 VPN 线路，请先选择场景。", 0x40)
		return
	}
	account, e := readAccount(sel.slot())
	if e != nil || (sel.server != "" && account.Server != sel.server) {
		showAccount()
		return
	}
	server := account.Server
	account = savedAccount{}
	lib, e := currentLibrary()
	if e != nil || tray.catalog.checkSnapshot(lib) != nil {
		showError(errChanged)
		return
	}
	payload := server
	scopeText := "使用网关允许的私网范围，未下发范围时使用私有 IPv4 网段。"
	if sel.server != "" {
		scope, err := sel.sceneScope(tray.catalog, lib)
		switch err {
		case nil:
			payload = scopedGateway(server, scope)
			scopeText = fmt.Sprintf("仅接入当前场景和网关共同允许的私网（候选 %d 段）。", len(scope))
		case errSceneUnsupported:
			scopeText = "当前场景包含不支持的规则。此次不应用场景分流。" + scopeText
		default:
			showError(err)
			return
		}
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	if !message("连接 VPN", server+"\n\n"+scopeText+"\n\n将使用已保存的账号连接一次。Windows 会请求授权，首次使用可能安装 Wintun 驱动。连接期间会添加临时网卡、路由和 DNS，影响所有应用。是否继续？", 0x134) {
		return
	}
	fresh, e := currentLibrary()
	if e != nil || tray.catalog.checkSnapshot(fresh) != nil || fresh != lib || tray.quitting || sel != homeSelection() || !tray.canStart() {
		showError(errChanged)
		return
	}
	exe, e := os.Executable()
	if e != nil {
		return
	}
	id := fmt.Sprintf("%d-%s", os.Getpid(), rand.Text())
	payload = "@" + sel.slot() + "\n" + payload
	s := &tray.session
	args, e := s.systemArgs(id, payload)
	if e != nil {
		showError(e)
		return
	}
	tray.start()
	tray.homeSession = true
	refreshTray()
	if e = s.launchWorker(tray.hwnd, exe, systemSignalID(id, payload), args); e != nil {
		s.close()
		tray.homeSession = false
		tray.finish(exitCancelled)
		refreshTray()
		if e != errCancelled {
			showError(e)
		}
		return
	}
	if tray.quitting {
		stopTray()
	}
}
func pollHome() {
	s := &tray.session
	if s.proc == 0 {
		return
	}
	if s.gateway != 0 {
		if r, _ := windows.WaitForSingleObject(s.verified, 0); r == windows.WAIT_OBJECT_0 {
			s.releaseGateway()
		}
	}
	r, e := windows.WaitForSingleObject(s.proc, 0)
	if e != nil {
		stopTray()
		return
	}
	if r == windows.WAIT_OBJECT_0 {
		cleaned, e := windows.WaitForSingleObject(s.cleaned, 0)
		failed, _ := windows.WaitForSingleObject(s.failed, 0)
		s.close()
		tray.homeSession = false
		switch {
		case e != nil || cleaned != windows.WAIT_OBJECT_0:
			tray.finish(exitCleanup)
		case failed == windows.WAIT_OBJECT_0:
			tray.finish(exitLost)
		default:
			tray.finish(exitCancelled)
			tray.detail = "已断开"
		}
		refreshTray()
		if tray.quitting && tray.phase != trayUnverified {
			exitTray()
			return
		}
		tray.quitting = false
		showTray()
		return
	}
	switch s.systemNotice(tray.phase == trayStopping) {
	case noticeOnline:
		tray.ready(time.Now())
	case noticeFailed, noticeEnded:
		tray.phase = trayStopping
		tray.detail = "请查看连接详情"
	case noticeStopping:
		tray.stopping()
	}
	if visible() || time.Since(tray.lastPoll) > time.Second {
		tray.lastPoll = time.Now()
		refreshTray()
	}
}
