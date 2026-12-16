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

// No configuration, endpoint or login data crosses the privilege boundary.
func runSystemWorker(id string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var s traySession
	defer s.close()
	if s.attach(id) != nil || s.openSignals("system-"+id) != nil {
		return errCancelled
	}
	d := loginDialog{system: &s, verify: func(ctx context.Context, server, user, password string) loginResult {
		if s.stopped() {
			return loginResult{status: loginUnavailable}
		}
		return connectTunnel(ctx, server, user, password, openSystem)
	}}
	err := d.show(0)
	if d.cleanupWarning {
		return errCleanup
	}
	if err != nil && !errors.Is(err, errCancelled) {
		return err
	}
	return windows.SetEvent(s.cleaned)
}

func (d *loginDialog) launchSystem() {
	if d.system != nil || d.stopped != nil || d.finished || d.child != nil || d.pending != nil || d.closing || tray.previewLocked || tray.quitting || trayBuild != "1" || !tray.canStart() {
		return
	}
	ui := settingsDialog{hwnd: d.hwnd}
	prompt := "系统 VPN 将申请 Windows 授权，首次使用可能安装 Wintun 驱动。登录后会创建临时网卡，所有应用都可使用内网路由。未下发分流范围时使用私有 IPv4 网段，保留本地已有路由。系统可能将公网域名也交给 VPN DNS。\n\n请在授权后的窗口重新输入可信服务器和账号。关闭窗口即断开。继续吗？"
	result, _, _ := user32.NewProc("MessageBoxW").Call(d.hwnd, uintptr(unsafe.Pointer(wide(prompt))), uintptr(unsafe.Pointer(wide("系统 VPN"))), 0x134)
	if result != 6 || d.closing || tray.quitting {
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
	d.child = child
	if err = child.launchWorker(d.hwnd, exe, "system-"+id, windows.ComposeCommandLine([]string{"-system-worker", id})); err != nil {
		child.close()
		d.child = nil
		ui.label(loginStatus, "未启动系统 VPN。请核对 Windows 授权。")
		if d.closing {
			d.requestClose()
		}
		return
	}
	d.finished = true
	d.showSession(true)
	for _, i := range []uintptr{loginSystem, formSave, loginServer, loginServerTitle} {
		user32.NewProc("ShowWindow").Call(ui.ctrl(i), 0)
	}
	ui.label(loginHeading, "系统 VPN")
	ui.label(loginElapsed, "此窗口用于停止本次连接")
	ui.label(loginTraffic, "请在授权后的窗口输入账号密码")
	ui.label(loginStatus, "请在系统 VPN 窗口完成登录。关闭任一窗口均会断开。")
	ui.label(formCancel, "停止")
}

func (d *loginDialog) pollSystem() {
	s := d.child
	if s.proc == 0 {
		return
	}
	ui := settingsDialog{hwnd: d.hwnd}
	if result, _ := windows.WaitForSingleObject(s.proc, 0); result != windows.WAIT_OBJECT_0 {
		if !d.closing {
			if ended, _ := windows.WaitForSingleObject(s.restored, 0); ended == windows.WAIT_OBJECT_0 {
				ui.label(loginHeading, "系统 VPN 已断开")
				ui.label(loginElapsed, "内网转发已停止")
				ui.label(loginTraffic, "请查看系统 VPN 窗口中的断开原因。")
				ui.label(loginStatus, "没有自动重连。关闭窗口后可重新手动连接。")
				ui.label(formCancel, "关闭")
			} else if ready, _ := windows.WaitForSingleObject(s.ready, 0); ready == windows.WAIT_OBJECT_0 {
				ui.label(loginTraffic, "连接详情和实时状态请查看系统 VPN 窗口。")
				ui.label(loginStatus, "用完请点“停止”，等待临时网卡和路由撤销。")
			}
		}
		return
	}
	cleaned, _ := windows.WaitForSingleObject(s.cleaned, 0)
	s.close()
	d.child = nil
	if cleaned != windows.WAIT_OBJECT_0 {
		user32.NewProc("MessageBoxW").Call(d.hwnd, uintptr(unsafe.Pointer(wide(systemCleanupWarning))), uintptr(unsafe.Pointer(wide("系统 VPN"))), 0x30)
	}
	d.requestClose()
}
