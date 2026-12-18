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
	slot, payload, err := unpackDial(payload)
	if err != nil {
		return errCancelled
	}
	if slot != "" {
		return runHomeWorker(&s, id, slot, payload)
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errCancelled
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

// Rebuild before and after the modal confirmation. A different endpoint,
// scope or displayed selection always requires a new review.
type systemLaunch struct {
	selected               systemSelection
	payload, review, label string
}

func (d *loginDialog) prepareSystem(scoped bool, library func() (string, error)) (systemLaunch, error) {
	sel := d.selection
	if d.server != sel.server || (d.settingsEntry != nil && !d.settingsEntry.permits(sel, scoped)) {
		return systemLaunch{}, errChanged
	}
	plan := systemLaunch{selected: sel, payload: d.server}
	candidates := 0
	switch {
	case scoped && d.settingsEntry != nil:
		if _, err := d.checkedSettingsScene(library); err != nil {
			return systemLaunch{}, err
		}
		plan.payload = d.settingsEntry.payload
		candidates = d.settingsEntry.count
	case scoped:
		if sel.temporary || d.server == "" || !d.lineCurrent() {
			return systemLaunch{}, errChanged
		}
		lib, err := library()
		if err != nil {
			return systemLaunch{}, errLibrary
		}
		scope, err := sel.sceneScope(tray.catalog, lib)
		if err != nil {
			return systemLaunch{}, err
		}
		plan.payload = scopedGateway(d.server, scope)
		candidates = len(scope)
	default:
		review, err := sel.review(tray.catalog, previewOnly())
		if err != nil || !d.lineCurrent() {
			return systemLaunch{}, errChanged
		}
		plan.review = review
	}
	if scoped {
		plan.review = sel.scopeReview(tray.catalog, candidates)
	}
	plan.label = sel.sessionLabel(tray.catalog, candidates)
	if plan.label == "" || scoped != (candidates > 0) {
		return systemLaunch{}, errChanged
	}
	return plan, nil
}

func (d *loginDialog) launchSystem(scoped bool) {
	if d.system != nil || d.stopped != nil || d.finished || d.child != nil || d.pending != nil || d.closing || tray.previewLocked || tray.quitting || trayBuild != "1" || !tray.canStart() {
		return
	}
	ui := settingsDialog{hwnd: d.hwnd}
	plan, err := d.prepareSystem(scoped, currentLibrary)
	if err != nil {
		ui.label(loginStatus, err.Error())
		return
	}
	prompt := "系统 VPN 将申请 Windows 授权，首次使用可能安装 Wintun 驱动。登录后会创建临时网卡，所有应用都可使用内网路由。未下发分流范围时使用私有 IPv4 网段，保留本地已有路由。系统可能将公网域名也交给 VPN DNS。\n\n" + plan.review + "\n\n关闭窗口即断开。继续吗？"
	result, _, _ := user32.NewProc("MessageBoxW").Call(d.hwnd, uintptr(unsafe.Pointer(wide(prompt))), uintptr(unsafe.Pointer(wide("系统 VPN"))), 0x134)
	if result != 6 || d.closing || tray.quitting {
		return
	}
	if !tray.canStart() || tray.previewLocked || d.child != nil || d.pending != nil || d.finished {
		return
	}
	if fresh, e := d.prepareSystem(scoped, currentLibrary); e != nil || fresh != plan {
		ui.label(loginStatus, errChanged.Error())
		return
	}
	payload := plan.payload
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
	d.sessionLabel = plan.label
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
