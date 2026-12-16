package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Only a validated gateway may be prefilled. Login stays in the worker.
func runSystemWorker(id string, selected bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var s traySession
	defer s.close()
	if s.attach(id) != nil {
		return errCancelled
	}
	payload, err := s.acceptGateway(id, selected)
	if err != nil {
		return err
	}
	server := payload
	open := systemOpener(openSystem)
	if selected {
		host, scope, e := parseGateway(payload)
		if e != nil {
			return errCancelled
		}
		server = host
		if scope != nil {
			open = systemWithScope(scope)
		}
	}
	d := loginDialog{system: &s, server: server, scoped: server != payload, verify: func(ctx context.Context, server, user, password string) loginResult {
		if s.stopped() {
			return loginResult{status: loginUnavailable}
		}
		return connectTunnel(ctx, server, user, password, open)
	}}
	err = d.show(0)
	if d.cleanupWarning {
		return errCleanup
	}
	if err != nil && !errors.Is(err, errCancelled) {
		return err
	}
	return windows.SetEvent(s.cleaned)
}

func (d *loginDialog) launchSystem(scoped bool) {
	if d.settingsEntry != nil && !d.settingsEntry.permits(d.selection, scoped) {
		return
	}
	if d.system != nil || d.stopped != nil || d.finished || d.child != nil || d.pending != nil || d.closing || tray.previewLocked || tray.quitting || trayBuild != "1" || !tray.canStart() {
		return
	}
	ui := settingsDialog{hwnd: d.hwnd}
	review, err := d.selection.review(tray.catalog, previewOnly())
	if err != nil || d.selection.server != d.server {
		ui.label(loginStatus, errChanged.Error())
		return
	}
	if d.settingsEntry != nil && !scoped && !d.lineCurrent() {
		ui.label(loginStatus, errChanged.Error())
		return
	}
	selected := d.selection
	payload := d.server
	candidates := 0
	if scoped {
		if d.selection.temporary || d.server == "" || !d.lineCurrent() {
			ui.label(loginStatus, "请先选择跟随当前场景的 VPN 线路。")
			return
		}
		lib, e := currentLibrary()
		if e != nil {
			ui.label(loginStatus, errLibrary.Error())
			return
		}
		scope, e := d.selection.sceneScope(tray.catalog, lib)
		if e != nil {
			ui.label(loginStatus, e.Error())
			return
		}
		payload = scopedGateway(d.server, scope)
		candidates = len(scope)
		review = selected.scopeReview(tray.catalog, candidates)
	}
	label := selected.sessionLabel(tray.catalog, candidates)
	if label == "" || scoped != (candidates > 0) {
		ui.label(loginStatus, errChanged.Error())
		return
	}
	prompt := "系统 VPN 将申请 Windows 授权，首次使用可能安装 Wintun 驱动。登录后会创建临时网卡，所有应用都可使用内网路由。未下发分流范围时使用私有 IPv4 网段，保留本地已有路由。系统可能将公网域名也交给 VPN DNS。\n\n" + review + "\n\n关闭窗口即断开。继续吗？"
	result, _, _ := user32.NewProc("MessageBoxW").Call(d.hwnd, uintptr(unsafe.Pointer(wide(prompt))), uintptr(unsafe.Pointer(wide("系统 VPN"))), 0x134)
	if result != 6 || d.closing || tray.quitting {
		return
	}
	if _, err = d.selection.review(tray.catalog, previewOnly()); err != nil || !tray.canStart() || tray.previewLocked {
		ui.label(loginStatus, errChanged.Error())
		return
	}
	if selected != d.selection || !d.lineCurrent() || selected.sessionLabel(tray.catalog, candidates) != label {
		ui.label(loginStatus, errChanged.Error())
		return
	}
	ui.label(loginPassword, "")
	ui.label(loginUser, "")
	exe, err := os.Executable()
	if err != nil {
		return
	}
	id := fmt.Sprintf("%d-%s", os.Getpid(), rand.Text())
	child := new(traySession)
	args, err := child.systemArgs(id, payload)
	if err != nil {
		child.close()
		ui.label(loginStatus, "无法传递已选网关，未启动系统 VPN。")
		return
	}
	d.child = child
	if err = child.launchWorker(d.hwnd, exe, systemSignalID(id, payload), args); err != nil {
		child.close()
		d.child = nil
		ui.label(loginStatus, "未启动系统 VPN。请核对 Windows 授权。")
		if d.closing {
			d.requestClose()
		}
		return
	}
	d.finished = true
	d.scoped = scoped
	d.sessionLabel = label
	if !d.closing {
		d.showSystemParent()
	}
}

func (d *loginDialog) showSystemParent() {
	ui := settingsDialog{hwnd: d.hwnd}
	d.showSession(true)
	for _, i := range []uintptr{loginSystem, loginSceneVPN, loginSceneCheck, formSave, loginServer, loginServerTitle, loginLine, loginLineTitle} {
		user32.NewProc("ShowWindow").Call(ui.ctrl(i), 0)
	}
	d.renderNotice(noticeWaiting)
	user32.NewProc("ShowWindow").Call(ui.ctrl(loginReturn), 4)         // SW_SHOWNOACTIVATE
	user32.NewProc("SendMessageW").Call(d.hwnd, 0x401, loginReturn, 0) // DM_SETDEFID
}

func (d *loginDialog) pollSystem() {
	s := d.child
	if s == nil || s.proc == 0 {
		return
	}
	if s.gateway != 0 {
		if ack, _ := windows.WaitForSingleObject(s.verified, 0); ack == windows.WAIT_OBJECT_0 {
			s.releaseGateway()
		}
	}
	if result, err := windows.WaitForSingleObject(s.proc, 0); err != nil {
		d.renderNotice(noticeUnknown)
		return
	} else if result != windows.WAIT_OBJECT_0 {
		d.renderNotice(s.systemNotice(d.closing))
		return
	}
	cleaned, err := windows.WaitForSingleObject(s.cleaned, 0)
	s.close()
	d.child = nil
	if err == nil && cleaned == windows.WAIT_OBJECT_0 {
		d.renderNotice(noticeStopping)
	} else {
		d.renderNotice(noticeCleanup)
		user32.NewProc("MessageBoxW").Call(d.hwnd, uintptr(unsafe.Pointer(wide(systemCleanupWarning))), uintptr(unsafe.Pointer(wide("系统 VPN"))), 0x30)
	}
	d.requestClose()
}
