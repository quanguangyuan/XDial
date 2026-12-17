package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	loginHeading = 501 + iota
	loginServer
	loginUser
	loginPassword
	loginReveal
	loginStatus
	loginUserTitle
	loginPasswordTitle
	loginElapsed
	loginTraffic
	loginConnections
	loginFailures
	loginSystem
	loginServerTitle
	loginLineTitle
	loginLine
	loginSceneVPN
	loginSceneCheck
	loginCoverage
	loginCoverageSummary
	loginPrefixes
	loginTargetTitle
	loginTarget
	loginTargetResult
	loginReturn
	loginDNS
	loginDNSDetails
	loginExcluded
)

// Only the single-host worker returns input to its caller.
type loginDialog struct {
	editor          *accountEditor
	dialSlot        string
	hwnd, font      uintptr
	system          *traySession // elevated worker only
	child           *traySession // standard user only
	trackingMenu    bool
	notice          systemNotice // last status rendered by the tray parent
	sessionLabel    string       // reviewed selection, standard user only
	cleanupWarning  bool
	scoped          bool
	settingsEntry   *settingsLoginReview // settings review only, never a credential form
	viewingCoverage bool
	viewingDNS      bool
	viewingExcluded bool
	check           *sceneCheckDialog
	server          string
	selection       systemSelection
	lines           []accountLine
	stopped         func() bool
	verify          func(context.Context, string, string, string) loginResult
	pending         chan loginResult
	cancel          context.CancelFunc
	closing         bool
	web             *webSession
	edge            *edgeSession
	since           time.Time
	refreshed       time.Time
	finished        bool
	user, password  string // worker only, never sent to the tray
}

var loginWindow *loginDialog
var loginCallback = windows.NewCallback(loginProc)

func (d *loginDialog) template() []uint16 {
	if d.editor != nil {
		return d.editor.template(d.server)
	}
	if d.settingsEntry != nil {
		return d.settingsEntry.template()
	}
	const tab = 0x10000
	const edit = tab | 0x800080
	title, hint, action := "选择 VPN 连接方式", "普通浏览器请先点“系统 VPN”。使用专用 Edge 请在此输入账号密码。", "连接 Edge"
	serverStyle := uint32(edit)
	if d.server != "" {
		serverStyle |= 0x800
	}
	if d.stopped != nil {
		title, hint, action = "登录并连接 VPN", "请核对服务器。仅用于本次连接，不保存账号密码。", "登录并连接"
	}
	if d.system != nil {
		title, hint, action = "连接系统 VPN", "常用浏览器和其他应用均可使用内网。只在本次连接使用账号密码。", "登录并连接"
		if d.server != "" {
			hint = "已沿用当前线路的网关。请核对服务器后输入账号密码。更换线路请先取消。"
		}
	}
	if d.scoped {
		title = "按场景网段连接系统 VPN"
		hint = "仅接入场景与网关共同允许的私网。请核对服务器后输入账号密码。"
	}
	var offset uint16
	if len(d.lines) > 0 {
		offset = 39
	}
	var extra uint16
	if d.system == nil && d.stopped == nil && (d.selection.server != "" || len(d.lines) > 0) {
		extra = 26
	}
	b := newDialogTemplate("XDial 账号", 266, 215+offset+extra)
	b.item(0x82, loginHeading, 0x80, 14, 10, 238, 20, title)
	if offset != 0 {
		b.item(0x82, loginLineTitle, 0x80, 14, 37, 238, 12, "本次 VPN 线路（不修改场景）")
		b.item(0x85, loginLine, tab|0x00200003, 14, 50, 238, 125, "")
	}
	b.item(0x82, loginServerTitle, 0x80, 14, offset+37, 238, 12, "服务器（主机名或 IPv4，可带端口）")
	b.item(0x81, loginServer, serverStyle, 14, offset+50, 238, 19, d.server)
	b.item(0x82, loginUserTitle, 0x80, 14, offset+76, 238, 11, "用户名")
	b.item(0x81, loginUser, edit, 14, offset+88, 238, 19, "")
	b.item(0x82, loginPasswordTitle, 0x80, 14, offset+113, 238, 11, "密码")
	b.item(0x81, loginPassword, edit|0x20, 14, offset+125, 193, 19, "") // ES_PASSWORD
	b.item(0x80, loginReveal, tab|3, 212, offset+125, 40, 19, "显示")
	if d.stopped == nil {
		for i, id := range []uint16{loginElapsed, loginTraffic, loginConnections, loginFailures} {
			b.item(0x82, id, 0x80, 14, offset+uint16(76+18*i), 238, 16, "")
		}
	}
	b.item(0x82, loginStatus, 0x80, 14, offset+151, 238, 26, hint)
	if d.system == nil && d.stopped == nil {
		b.item(0x80, loginSystem, tab, 14, offset+182, 96, 20, "系统 VPN…")
		b.item(0x80, loginReturn, tab, 14, offset+182, 96, 20, "返回系统 VPN")
	}
	if extra != 0 {
		b.item(0x80, loginSceneCheck, tab, 14, offset+208, 96, 20, "检查场景网段…")
		b.item(0x80, loginSceneVPN, tab, 116, offset+208, 136, 20, "系统 VPN · 按场景连接…")
	}
	if d.system != nil {
		b.item(0x80, loginCoverage, tab, 14, 182, 96, 20, "接入范围…")
		b.item(0x80, loginExcluded, tab, 115, 182, 64, 20, "未接入")
		b.item(0x80, loginDNS, tab, 184, 182, 68, 20, "VPN DNS")
		b.item(0x81, loginDNSDetails, tab|0x00a00844, 14, 34, 238, 144, "")
		b.item(0x82, loginCoverageSummary, 0x80, 14, 34, 238, 33, "")
		b.item(0x81, loginPrefixes, tab|0x00a00844, 14, 68, 238, 54, "") // read-only multiline, vertical scroll
		b.item(0x82, loginTargetTitle, 0x80, 14, 131, 68, 14, "IPv4 或网段")
		b.item(0x81, loginTarget, edit, 84, 127, 168, 19, "")
		b.item(0x82, loginTargetResult, 0x80, 14, 151, 238, 26, "")
	}
	b.item(0x80, formCancel, tab, 120, offset+182, 58, 20, "取消")
	b.item(0x80, formSave, tab|1, 184, offset+182, 68, 20, action)
	return b.template()
}

func showAccount() {
	if tray.menu || formDraft != nil || tray.quitting || settingsWindow != nil || loginWindow != nil {
		return
	}
	if tray.previewLocked {
		message("账号", "纯离线预览不支持登录。请从开始菜单打开 XDial。", 0x40)
		return
	}
	if !tray.canStart() {
		message("账号", "请先断开连接或退出连接态预览。", 0x40)
		return
	}
	if homeMode() {
		showAccountDialog(homeSelection())
		return
	}
	showAccountDialog(tray.catalog.systemSelection(previewOnly()))
}

func showLineAccount(sel systemSelection) {
	if sel.server == "" || tray.previewLocked || previewOnly() || !tray.canStart() || tray.quitting || formDraft != nil || loginWindow != nil {
		return
	}
	if _, err := sel.review(tray.catalog, false); err != nil {
		showError(err)
		return
	}
	lib, err := currentLibrary()
	if err != nil {
		showError(err)
		return
	}
	if err = tray.catalog.checkSnapshot(lib); err != nil {
		showError(err)
		return
	}
	showAccountDialog(sel)
}

// F3 already holds the menu guard. F10 owns its nested dialogs.
func showAccountDialog(sel systemSelection) {
	d := loginDialog{server: sel.server, selection: sel, editor: &accountEditor{}}
	d.showFromTray()
}

func (d *loginDialog) showFromTray() {
	previous := tray.menu
	tray.menu = true
	defer func() {
		tray.menu = previous
		if tray.quitting {
			if settingsWindow != nil {
				user32.NewProc("EndDialog").Call(settingsWindow.hwnd, formCancel)
				return
			}
			exitTray()
		}
	}()
	if err := d.show(dialogOwner()); err != nil && !errors.Is(err, errCancelled) {
		showError(err)
	}
}

func promptLocal(server string, stopped func() bool) (string, string, error) {
	if !validVPNServer(server) || stopped == nil || stopped() {
		return "", "", errCancelled
	}
	d := loginDialog{server: server, stopped: stopped}
	if err := d.show(0); err != nil {
		return "", "", err
	}
	if stopped() || d.user == "" || d.password == "" {
		return "", "", errCancelled
	}
	return d.user, d.password, nil
}

func (d *loginDialog) show(owner uintptr) error {
	var instance windows.Handle
	template := d.template()
	if loginWindow != nil || len(template) == 0 || windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance) != nil {
		return errors.New("无法打开账号窗口")
	}
	loginWindow = d
	defer func() {
		d.disconnect()
		if pending := d.pending; pending != nil {
			go func() {
				if late := <-pending; late.session != nil {
					late.session.close()
				}
			}()
		}
		loginWindow = nil
		if d.notice != noticeNone {
			refreshTray()
		}
		if d.font != 0 {
			gdi.NewProc("DeleteObject").Call(d.font)
		}
	}()
	result, _, _ := user32.NewProc("DialogBoxIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&template[0])), owner, loginCallback, 0)
	if result == ^uintptr(0) {
		return errors.New("无法打开账号窗口")
	}
	if result != formSave {
		return errCancelled
	}
	return nil
}

func (d *loginDialog) submit() {
	ui := settingsDialog{hwnd: d.hwnd}
	if d.finished || d.pending != nil || d.child != nil {
		return
	}
	server, ok := formText(ui.ctrl(loginServer))
	if !ok || !validVPNServer(server) || (d.server != "" && server != d.server) {
		ui.label(loginStatus, "请核对服务器地址和端口，不要填写网址或路径。")
		return
	}
	if !d.lineCurrent() {
		ui.label(loginStatus, errChanged.Error())
		return
	}
	user, ok := formText(ui.ctrl(loginUser))
	if !ok || strings.TrimSpace(user) == "" {
		ui.label(loginStatus, "请输入用户名。")
		return
	}
	var buf [1025]uint16
	defer clear(buf[:])
	n, _, _ := user32.NewProc("GetDlgItemTextW").Call(d.hwnd, loginPassword, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || n >= uintptr(len(buf)) {
		ui.label(loginStatus, "请输入密码。")
		return
	}
	password := windows.UTF16ToString(buf[:n])
	ui.label(loginPassword, "")
	ui.label(loginUser, "")
	if d.stopped != nil {
		if d.stopped() {
			user32.NewProc("EndDialog").Call(d.hwnd, formCancel)
			return
		}
		d.user, d.password = user, password
		user32.NewProc("EndDialog").Call(d.hwnd, formSave)
		return
	}
	d.beginConnection(server, user, password)
}
func (d *loginDialog) beginConnection(server, user, password string) {
	ui := settingsDialog{hwnd: d.hwnd}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	ch := make(chan loginResult, 1)
	d.pending = ch
	for _, id := range []uintptr{loginServer, loginPassword, loginUser, loginReveal, formSave, loginSystem, loginSceneVPN, loginSceneCheck, loginLine} {
		ui.enable(id, false)
	}
	ui.label(loginStatus, "正在验证证书、登录并建立 VPN 隧道…")
	if d.system != nil {
		windows.SetEvent(d.system.starting)
	}
	verify := d.verify
	go func() { ch <- verify(ctx, server, user, password) }()
}

// The connected page replaces the cleared credential fields. Keep website
// names and gateway answers out of both the status display and logs.
func (d *loginDialog) showSession(connected bool) {
	ui := settingsDialog{hwnd: d.hwnd}
	show := func(visible bool, ids ...uintptr) {
		var cmd uintptr
		if visible {
			cmd = 5
		}
		for _, id := range ids {
			user32.NewProc("ShowWindow").Call(ui.ctrl(id), cmd)
		}
	}
	show(!connected, loginUserTitle, loginUser, loginPasswordTitle, loginPassword, loginReveal)
	show(connected, loginElapsed, loginTraffic, loginConnections, loginFailures)
	if d.system != nil {
		show(connected && d.web != nil && d.web.systemPlan != nil, loginCoverage)
		show(false, loginExcluded, loginDNS, loginDNSDetails, loginCoverageSummary, loginPrefixes, loginTargetTitle, loginTarget, loginTargetResult)
	}
}

func (d *loginDialog) closeEdge() {
	if d.edge != nil {
		d.edge.stop()
		d.edge = nil
	}
}

func (d *loginDialog) refreshSession(now time.Time) {
	ui := settingsDialog{hwnd: d.hwnd}
	if d.edge != nil {
		select {
		case <-d.edge.exited:
			d.closeEdge()
			d.refreshed = time.Time{}
			ui.label(loginStatus, "专用 Edge 已退出。可重新打开，无需再次登录。")
			ui.enable(formSave, true)
		default:
		}
	}
	if now.Sub(d.refreshed) < time.Second {
		return
	}
	d.refreshed = now
	elapsed := int(now.Sub(d.since) / time.Second)
	ui.label(loginElapsed, fmt.Sprintf("已连接 %02d:%02d:%02d    隧道 DNS %d 个", elapsed/3600, elapsed/60%60, elapsed%60, len(d.web.route.servers)))
	stats := d.web.stats()
	ui.label(loginTraffic, "隧道流量    ↓ "+trafficSize(float64(stats.DownBytes))+"    ↑ "+trafficSize(float64(stats.UpBytes)))
	if d.system != nil {
		if p := d.web.systemPlan; p != nil {
			ui.label(loginConnections, fmt.Sprintf("%s · 已接入 %d 条路由", p.coverage.mode(), len(p.routes)))
		}
		ui.label(loginFailures, d.web.systemDNS.summary())
		if d.viewingDNS {
			d.refreshDNS()
		}
		return
	}
	if d.edge == nil {
		ui.label(loginConnections, "等待打开专用 Edge 窗口")
		ui.label(loginFailures, "仅支持 HTTPS 端口 443 和 8443")
		return
	}
	m := &d.edge.proxy.stats
	ui.label(loginConnections, fmt.Sprintf("本次 Edge 已建立 %d 条 TCP 连接", m.connections.Load()))
	ui.label(loginFailures, fmt.Sprintf("解析失败 %d    连接失败 %d    不支持 %d", m.dnsErrors.Load(), m.connectErrors.Load(), m.unsupported.Load()))
}

func (d *loginDialog) disconnect() {
	if d.system != nil && d.web != nil && d.hwnd != 0 {
		d.showCoverage(false)
		ui := settingsDialog{hwnd: d.hwnd}
		user32.NewProc("ShowWindow").Call(ui.ctrl(loginCoverage), 0)
	}
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	d.closeEdge()
	if d.web != nil {
		d.web.close()
		if d.web.cleanupFailed != nil && d.web.cleanupFailed() {
			d.cleanupWarning = true
		}
		d.web = nil
	}
}
func (d *loginDialog) requestClose() {
	d.closing = true
	if d.system != nil {
		windows.SetEvent(d.system.stopping)
	}
	if d.check != nil && d.check.hwnd != 0 {
		user32.NewProc("EndDialog").Call(d.check.hwnd, formCancel)
	}
	if d.child != nil {
		ui := settingsDialog{hwnd: d.hwnd}
		if err := windows.SetEvent(d.child.stop); err != nil {
			d.closing = false
			tray.quitting = false
			d.renderNotice(noticeUnknown)
			ui.label(loginStatus, "未能发送停止请求。请返回系统 VPN 窗口手动断开。")
			return
		}
		d.renderNotice(noticeStopping)
		ui.enable(loginReturn, false)
		ui.label(loginStatus, "正在等待系统 VPN 退出…")
		ui.enable(formCancel, false)
		return
	}
	if d.pending != nil {
		d.cancel()
		ui := settingsDialog{hwnd: d.hwnd}
		ui.label(loginStatus, "正在取消并清理连接…")
		ui.enable(formCancel, false)
		return
	}
	d.disconnect()
	user32.NewProc("EndDialog").Call(d.hwnd, formCancel)
}

func loginProc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	d := loginWindow
	if d == nil {
		return 0
	}
	ui := settingsDialog{hwnd: hwnd}
	if d.editor != nil {
		return d.editor.handle(d, ui, msg, w, l)
	}
	switch msg {
	case 0x110:
		d.hwnd = hwnd
		if button := ui.ctrl(loginReturn); button != 0 {
			user32.NewProc("ShowWindow").Call(button, 0)
		}
		if !d.initLines() {
			user32.NewProc("EndDialog").Call(hwnd, ^uintptr(0))
			return 1
		}
		if d.stopped == nil && d.settingsEntry == nil {
			d.showSession(false)
			if ui.ctrl(loginSceneVPN) != 0 {
				d.enableSceneButtons()
			}
		}
		if t, _, _ := user32.NewProc("SetTimer").Call(hwnd, 1, 180, 0); t == 0 {
			user32.NewProc("EndDialog").Call(hwnd, ^uintptr(0))
			return 1
		}
		dpi, _, _ := user32.NewProc("GetDpiForWindow").Call(hwnd)
		d.font, _, _ = gdi.NewProc("CreateFontW").Call(uintptr(-int(22*dpi/96)), 0, 0, 0, 650, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Microsoft YaHei UI"))))
		if d.font != 0 {
			ui.send(loginHeading, 0x30, d.font, 1)
		}
		if d.system != nil && d.dialSlot != "" {
			a, e := readAccount(d.dialSlot)
			if e != nil || a.Server != d.server || d.system.stopped() {
				windows.SetEvent(d.system.failed)
				user32.NewProc("EndDialog").Call(hwnd, formCancel)
				return 1
			}
			d.showSession(true)
			ui.label(loginHeading, "正在连接 VPN")
			user32.NewProc("ShowWindow").Call(ui.ctrl(formSave), 0)
			d.beginConnection(a.Server, a.User, a.Password)
			return 1
		}
		if d.settingsEntry != nil {
			user32.NewProc("SetFocus").Call(ui.ctrl(formCancel))
			return 0
		}
		ui.send(loginPassword, 0xc5, 1024, 0)
		if d.server != "" {
			user32.NewProc("SetFocus").Call(ui.ctrl(loginUser))
			return 0
		}
		return 1
	case 0x113:
		if d.child != nil {
			d.pollSystem()
			return 1
		}
		if d.system != nil && d.system.stopped() && !d.closing {
			d.requestClose()
			return 1
		}
		if d.system != nil && !d.closing && d.system.takeFocus() {
			foregroundDialog(hwnd)
		}
		if d.stopped != nil && d.stopped() {
			user32.NewProc("EndDialog").Call(hwnd, formCancel)
			return 1
		}
		if d.web != nil {
			select {
			case <-d.web.done:
				status := d.web.endedStatus()
				d.refreshed = time.Time{}
				d.refreshSession(time.Now())
				if d.system != nil {
					windows.SetEvent(d.system.restored)
					windows.ResetEvent(d.system.ready)
				}
				d.disconnect()
				if d.system != nil {
					ui.label(loginConnections, "内网转发已停止")
				}
				ui.label(loginHeading, "VPN 已断开")
				ui.label(loginElapsed, "会话已结束 · 以下为上次统计")
				ui.label(loginStatus, status)
				if d.cleanupWarning {
					ui.label(loginStatus, systemCleanupWarning)
				}
				ui.enable(formSave, false)
				ui.label(formCancel, "关闭")
			default:
				d.refreshSession(time.Now())
			}
		}
		select {
		case result := <-d.pending:
			d.pending = nil
			d.finished = true
			d.web = result.session
			if result.status == systemCleanupWarning {
				d.cleanupWarning = true
			}
			if d.closing || tray.quitting {
				d.requestClose()
				return 1
			}
			ui.label(loginStatus, result.status)
			if d.web != nil {
				d.since = time.Now()
				d.showSession(true)
				d.refreshSession(time.Now())
				if d.system != nil {
					windows.SetEvent(d.system.ready)
					ui.label(loginHeading, d.systemHeading())
					ui.label(formCancel, "断开")
					user32.NewProc("ShowWindow").Call(ui.ctrl(formSave), 0)
					user32.NewProc("SetFocus").Call(ui.ctrl(formCancel))
					return 1
				}
				ui.label(loginHeading, "浏览器 VPN 已连接")
				ui.label(formCancel, "断开")
				ui.label(formSave, "打开 Edge")
				ui.enable(formSave, true)
				user32.NewProc("SetFocus").Call(ui.ctrl(formSave))
			} else {
				if d.system != nil {
					windows.SetEvent(d.system.failed)
				}
				if d.system != nil && result.issue != nil {
					d.showPlanIssue(result.issue)
				}
				ui.label(formCancel, "关闭")
				user32.NewProc("SetFocus").Call(ui.ctrl(formCancel))
			}
		default:
		}
		return 1
	case 0x10:
		d.requestClose()
		return 1
	case 0x111:
		if d.check != nil {
			return 1
		}
		if w == loginReturn {
			if d.child != nil && d.finished && !d.closing && !tray.quitting && !d.child.requestFocus() {
				ui.label(loginStatus, "无法找回窗口，请在任务栏查看系统 VPN。")
			}
			return 1
		}
		if d.settingsEntry != nil && !d.settingsEntry.allowsCommand(w&0xffff) {
			return 1
		}
		if w&0xffff == loginTarget && w>>16 == 0x300 { // EN_CHANGE
			d.updateTarget()
			return 1
		}
		if w&0xffff == loginLine && w>>16 == 1 {
			d.chooseLine()
			return 1
		}
		if w>>16 != 0 {
			return 0
		}
		if w&0xffff == formCancel {
			d.requestClose()
			return 1
		}
		if d.pending != nil || d.closing || d.child != nil {
			return 1
		}
		switch w & 0xffff {
		case loginExcluded:
			d.toggleExcluded()
		case loginDNS:
			d.showDNS(!d.viewingDNS)
		case loginCoverage:
			d.showCoverage(!d.viewingCoverage)
		case loginSystem:
			d.launchSystem(false)
		case loginSceneCheck:
			d.openSceneCheck()
		case loginSceneVPN:
			d.launchSystem(true)
		case formSave:
			if d.system != nil && d.web != nil {
				return 1
			}
			if d.web == nil {
				d.submit()
				return 1
			}
			if d.edge != nil {
				return 1
			}
			edge, err := openTunnelEdge(d.web.route)
			if err != nil {
				ui.label(loginStatus, "隧道已连接，但无法启动独立 Edge。请检查 Edge 安装或系统策略。")
			} else {
				d.edge = edge
				d.refreshed = time.Time{}
				ui.label(loginStatus, "请在新 Edge 窗口输入 HTTPS 网址。保持本窗口打开，点断开结束隧道。")
				ui.enable(formSave, false)
				user32.NewProc("SetFocus").Call(ui.ctrl(formCancel))
			}
		case loginReveal:
			mask := uintptr(0x25cf)
			if ui.send(loginReveal, 0xf0, 0, 0) == 1 {
				mask = 0
			}
			ui.send(loginPassword, 0xcc, mask, 0)
			user32.NewProc("InvalidateRect").Call(ui.ctrl(loginPassword), 0, 1)
		}
		return 1
	}
	return 0
}
