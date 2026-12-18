package main

import (
	"crypto/rand"
	"fmt"
	"github.com/kafeifei/xdial/core/config"
	"golang.org/x/sys/windows"
	"os"
	"time"
	"unsafe"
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
	// A deliberate click replaces any pending recovery with a fresh intent.
	recoveryStop()
	if dialHome(false) == nil {
		recoveryManual()
	}
}

// errAutoSkipped marks a precondition that only the user can fix. Automatic
// recovery and launch connection stop instead of opening a window.
type errAutoSkipped struct{ reason string }

func (e errAutoSkipped) Error() string { return e.reason }

// dialHome starts one managed or portable dial. With auto set it never opens
// a window, never asks for authorization and only runs on the service build.
func dialHome(auto bool) error {
	skip := func(reason string, interactive func()) error {
		if !auto && interactive != nil {
			interactive()
		}
		return errAutoSkipped{reason}
	}
	if auto && !installedHome() {
		return errAutoSkipped{"便携版不支持自动连接"}
	}
	sel := homeSelection()
	if employeeProfile != "" && tray.catalog.scene(tray.catalog.active).vpnID == "" {
		return skip("当前场景全部直连，无需连接", func() { message("当前场景", "此场景全部直连，无需连接 VPN。", 0x40) })
	}
	if sel.temporary || (sel.server == "" && (employeeProfile != "" || tray.catalog.scene(tray.catalog.active).vpnID != "")) {
		return skip("当前场景没有可用的 VPN 线路", func() { message("XDial", "当前场景没有可用的 VPN 线路，请先选择场景。", 0x40) })
	}
	account, e := readAccount(sel.slot())
	if e != nil || (sel.server != "" && account.Server != sel.server) {
		return skip("未保存此线路的账号", showAccount)
	}
	server := account.Server
	account = savedAccount{}
	lib, e := currentLibrary()
	if e != nil || tray.catalog.checkSnapshot(lib) != nil {
		return skip("配置已变化，请手动连接", func() { showError(errChanged) })
	}
	payload := server
	scopeText := "使用网关允许的私网范围，未下发范围时使用私有 IPv4 网段。"
	internet := sel.server != "" && tray.catalog.scene(sel.scene).defaultID == sel.line
	if employeeProfile != "" {
		raw, err := packetProfile(lib, sel)
		if err != nil || validatePacket(raw) != nil {
			return skip("场景规则无法加载", func() { showError(errPacketRules) })
		}
		payload = packetRequest(sel)
		internet = true
		scopeText = "按当前场景的域名、IP 和随包规则分流，默认走直连。"
		if tray.catalog.scene(sel.scene).defaultID == sel.line {
			scopeText = "按当前场景的域名、IP 和随包规则分流，默认走 VPN。"
		}
		scopeText += "接管网关允许的 IPv4 和本机 IPv6。已有本地路由和范围外流量沿用系统网络。"
	} else if internet {
		raw, e := config.ProfileLibraryRuntime(lib)
		if e != nil {
			return skip("配置库无法读取", func() { showError(errLibrary) })
		}
		profile, e := config.ParseProfile([]byte(raw))
		if e != nil {
			return skip("配置库无法读取", func() { showError(errLibrary) })
		}
		payload, e = internetPayload(profile, sel)
		if e != nil {
			return skip(e.Error(), func() { showError(e) })
		}
		scopeText = "本场景默认走 VPN。将接入网关允许的公网和私网 IPv4，保留本地路由与手动直连网段。域名和远程规则未生效，部分国内流量也可能走 VPN。IPv6 仍由系统处理。"
	} else if sel.server != "" {
		scope, err := sel.sceneScope(tray.catalog, lib)
		switch err {
		case nil:
			payload = scopedGateway(server, scope)
			scopeText = fmt.Sprintf("仅接入当前场景和网关共同允许的私网（候选 %d 段）。", len(scope))
		case errSceneUnsupported:
			scopeText = "当前场景包含不支持的规则。此次不应用场景分流。" + scopeText
		default:
			return skip(err.Error(), func() { showError(err) })
		}
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	managed := installedHome()
	if managed && brokerPID() == 0 {
		// The service can still be starting after sign-in or resume.
		if auto {
			return errLease
		}
		showError(errLease)
		return errLease
	}
	if !managed {
		ok := message("连接 VPN", server+"\n\n"+scopeText+"\n\n将使用已保存的账号连接一次。Windows 会请求授权，首次使用可能安装 Wintun 驱动。连接期间会添加临时网卡、路由和 DNS，影响所有应用。是否继续？", 0x134)
		if !ok {
			return errCancelled
		}
	}
	fresh, e := currentLibrary()
	if e != nil || tray.catalog.checkSnapshot(fresh) != nil || fresh != lib || tray.quitting || sel != homeSelection() || !tray.canStart() {
		return skip("配置已变化，请手动连接", func() { showError(errChanged) })
	}
	exe, e := os.Executable()
	if e != nil {
		return errAutoSkipped{"无法定位程序"}
	}
	id := fmt.Sprintf("%d-%s", os.Getpid(), rand.Text())
	payload = "@" + sel.slot() + "\n" + payload
	s := &tray.session
	args, e := s.systemArgs(id, payload)
	if e != nil {
		return skip(e.Error(), func() { showError(e) })
	}
	tray.start()
	tray.homeSession = true
	tray.traffic = trafficMeter{}
	tray.diagnostic = diagnostics{home: true}
	tray.diagnostic.record(requestLaunch, time.Now())
	home.alias = homeAlias(id)
	home.internet = internet
	home.packet = employeeProfile != ""
	home.routed = false
	home.lastSample = time.Time{}
	home.expanded = false
	home.details = false
	layoutPanel()
	refreshTray()
	key := systemSignalID(id, payload)
	if managed {
		e = s.launchManaged(exe, key, id)
	} else {
		e = s.launchWorker(tray.hwnd, exe, key, args)
	}
	if e != nil {
		s.close()
		tray.homeSession = false
		tray.diagnostic.finish(exitCancelled, time.Now())
		tray.finish(exitCancelled)
		refreshTray()
		if e != errCancelled && !auto {
			showError(e)
		}
		return e
	}
	tray.diagnostic.record(workerStarted, time.Now())
	if tray.quitting {
		stopTray()
	}
	return nil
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
	s.observe(&tray.diagnostic, time.Now())
	if r == windows.WAIT_OBJECT_0 {
		cleaned, e := windows.WaitForSingleObject(s.cleaned, 0)
		failed, _ := windows.WaitForSingleObject(s.failed, 0)
		var code uint32
		if windows.GetExitCodeProcess(s.proc, &code) != nil {
			code = exitCleanup
		}
		s.close()
		tray.homeSession = false
		switch {
		case e != nil || cleaned != windows.WAIT_OBJECT_0:
			tray.diagnostic.finish(exitCleanup, time.Now())
			tray.finish(exitCleanup)
			recoveryEnded(exitCleanup)
		case failed == windows.WAIT_OBJECT_0:
			tray.diagnostic.finish(homeDiagnosticCode(code), time.Now())
			tray.finish(exitLost)
			tray.detail = "请检查账号、网关和接入范围"
			if code == exitRejected {
				tray.detail = "账号或证书未通过，请检查账号"
			}
			recoveryEnded(code)
		default:
			ended := uint32(exitCancelled)
			if tray.diagnostic.seen(stopRequested) {
				ended = 0
			}
			tray.diagnostic.finish(ended, time.Now())
			tray.finish(exitCancelled)
			tray.detail = "已断开"
			recoveryEnded(exitCancelled)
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
		if tray.phase == trayStarting {
			recoveryOnline()
		}
		tray.ready(time.Now())
		if on, e := windows.WaitForSingleObject(s.checking, 0); e == nil {
			home.routed = on == windows.WAIT_OBJECT_0
		}
		sampleHome(time.Now())
	case noticeFailed, noticeEnded:
		tray.phase = trayStopping
		tray.detail = "正在清理连接"
	case noticeStopping:
		tray.stopping()
	}
	if visible() || time.Since(tray.lastPoll) > time.Second {
		tray.lastPoll = time.Now()
		refreshTray()
	}
}

// A managed dial inherits the tray's standard user token. Never fall back
// to runas if service admission or startup fails.
func (s *traySession) launchManaged(exe, key, id string) error {
	if windows.GetCurrentProcessToken().IsElevated() || s.create(key) != nil {
		return errLease
	}
	var si windows.StartupInfo
	var pi windows.ProcessInformation
	si.Cb = uint32(unsafe.Sizeof(si))
	args := windows.ComposeCommandLine([]string{exe, "-managed-home-worker", id})
	if e := windows.CreateProcess(wide(exe), wide(args), nil, nil, false, 0, nil, nil, &si, &pi); e != nil {
		return errLease
	}
	windows.CloseHandle(pi.Thread)
	s.proc = pi.Process
	return nil
}
