package main

import (
	"errors"
	"strings"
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
)

// The tray checks an account only. A tunnel worker uses the same dialog
// after uplink preflight, with a fixed destination and a separate action.
type loginDialog struct {
	hwnd, font     uintptr
	server         string
	stopped        func() bool
	verify         func(string, string, string) string
	pending        chan string
	finished       bool
	user, password string // worker only, never sent to the tray
}

var loginWindow *loginDialog
var loginCallback = windows.NewCallback(loginProc)

func (d *loginDialog) template() []uint16 {
	const tab = 0x10000
	const edit = tab | 0x800080
	title, hint, action := "登录 VPN", "仅在点击登录后联网验证一次。不保存密码，不建立隧道。", "登录"
	serverStyle := uint32(edit)
	if d.server != "" {
		serverStyle |= 0x800
	}
	if d.stopped != nil {
		title, hint, action = "登录并连接 VPN", "请核对服务器。仅用于本次连接，不保存账号密码。", "登录并连接"
	}
	b := newDialogTemplate("XDial 账号", 266, 215)
	b.item(0x82, loginHeading, 0x80, 14, 10, 238, 20, title)
	b.item(0x82, 0xffff, 0x80, 14, 37, 238, 12, "服务器（主机名或 IPv4，可带端口）")
	b.item(0x81, loginServer, serverStyle, 14, 50, 238, 19, d.server)
	b.item(0x82, 0xffff, 0x80, 14, 76, 238, 11, "用户名")
	b.item(0x81, loginUser, edit, 14, 88, 238, 19, "")
	b.item(0x82, 0xffff, 0x80, 14, 113, 238, 11, "密码")
	b.item(0x81, loginPassword, edit|0x20, 14, 125, 193, 19, "") // ES_PASSWORD
	b.item(0x80, loginReveal, tab|3, 212, 125, 40, 19, "显示")
	b.item(0x82, loginStatus, 0x80, 14, 151, 238, 26, hint)
	b.item(0x80, formCancel, tab, 120, 182, 58, 20, "取消")
	b.item(0x80, formSave, tab|1, 184, 182, 68, 20, action)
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
	tray.menu = true
	defer func() { tray.menu = false }()
	d := loginDialog{server: tray.catalog.accountServer(previewOnly()), verify: verifyAccount}
	if err := d.show(tray.hwnd); err != nil && !errors.Is(err, errCancelled) {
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
		loginWindow = nil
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
	if d.finished || d.pending != nil {
		return
	}
	server, ok := formText(ui.ctrl(loginServer))
	if !ok || !validVPNServer(server) || (d.server != "" && server != d.server) {
		ui.label(loginStatus, "请核对服务器地址和端口，不要填写网址或路径。")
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
	ch := make(chan string, 1)
	d.pending = ch
	for _, id := range []uintptr{loginServer, loginPassword, loginUser, loginReveal, formSave, formCancel} {
		ui.enable(id, false)
	}
	ui.label(loginStatus, "正在验证服务器证书和账号，请稍候…")
	go func() { ch <- d.verify(server, user, password) }()
}

func loginProc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	d := loginWindow
	if d == nil {
		return 0
	}
	ui := settingsDialog{hwnd: hwnd}
	switch msg {
	case 0x110:
		d.hwnd = hwnd
		if t, _, _ := user32.NewProc("SetTimer").Call(hwnd, 1, 180, 0); t == 0 {
			user32.NewProc("EndDialog").Call(hwnd, ^uintptr(0))
			return 1
		}
		dpi, _, _ := user32.NewProc("GetDpiForWindow").Call(hwnd)
		d.font, _, _ = gdi.NewProc("CreateFontW").Call(uintptr(-int(22*dpi/96)), 0, 0, 0, 650, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Microsoft YaHei UI"))))
		if d.font != 0 {
			ui.send(loginHeading, 0x30, d.font, 1)
		}
		ui.send(loginPassword, 0xc5, 1024, 0)
		if d.server != "" {
			user32.NewProc("SetFocus").Call(ui.ctrl(loginUser))
			return 0
		}
		return 1
	case 0x113:
		if d.stopped != nil && d.stopped() {
			user32.NewProc("EndDialog").Call(hwnd, formCancel)
			return 1
		}
		select {
		case result := <-d.pending:
			d.pending = nil
			d.finished = true
			ui.label(loginStatus, result)
			ui.label(formCancel, "关闭")
			ui.enable(formCancel, true)
			user32.NewProc("SetFocus").Call(ui.ctrl(formCancel))
		default:
		}
		return 1
	case 0x10:
		if d.pending == nil {
			user32.NewProc("EndDialog").Call(hwnd, formCancel)
		}
		return 1
	case 0x111:
		if w>>16 != 0 || d.pending != nil {
			return 0
		}
		switch w & 0xffff {
		case formCancel:
			user32.NewProc("EndDialog").Call(hwnd, formCancel)
		case formSave:
			d.submit()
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
