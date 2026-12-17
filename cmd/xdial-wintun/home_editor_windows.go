package main

import (
	"errors"
	"os"
	"unsafe"
)

const (
	accountBadge = 610 + iota
	accountForget
)

type accountEditor struct {
	ready, shown bool
	background   uintptr
}

func (e *accountEditor) template(server string) []uint16 {
	const tab = 0x10000
	const edit = tab | 0x80
	const button = tab | 11 // BS_OWNERDRAW
	title := "登录 VPN"
	if employeeProfile != "" {
		title = "登录公司 VPN"
	}
	var dy uint16
	if server == "" {
		dy = 21
	}
	b := newDialogTemplate("XDial 账号", 258, 244+dy)
	b.item(0x82, accountBadge, 13, 18, 14, 34, 34, "")
	b.item(0x82, loginHeading, 0x80, 18, 55, 222, 23, title)
	if server == "" {
		b.item(0x82, loginServerTitle, 0x80, 18, 81, 222, 13, "服务器（可带端口）")
		b.item(0x81, loginServer, edit, 23, 100, 211, 13, "")
	} else {
		b.item(0x82, loginServer, 0x4080, 18, 80, 222, 14, server)
	}
	b.item(0x82, loginUserTitle, 0x80, 18, 100+dy, 222, 13, "用户名")
	b.item(0x81, loginUser, edit, 23, 119+dy, 211, 13, "")
	b.item(0x82, loginPasswordTitle, 0x80, 18, 143+dy, 222, 13, "密码")
	b.item(0x81, loginPassword, edit|0x20, 23, 162+dy, 180, 13, "")
	b.item(0x80, loginReveal, button, 211, 158+dy, 29, 21, "显示")
	b.item(0x82, loginStatus, 0x80, 18, 184+dy, 222, 20, "")
	b.item(0x80, accountForget, button, 17, 210+dy, 65, 22, "退出账号")
	b.item(0x80, formCancel, button, 135, 210+dy, 49, 22, "取消")
	b.item(0x80, formSave, button, 190, 210+dy, 51, 22, "确认")
	return b.template()
}
func (e *accountEditor) handle(d *loginDialog, ui settingsDialog, msg uint32, w, l uintptr) uintptr {
	h := ui.hwnd
	slot := d.selection.slot()
	end := func(result uintptr) { ui.label(loginPassword, ""); user32.NewProc("EndDialog").Call(h, result) }
	switch msg {
	case 0x110:
		d.hwnd = h
		e.background, _, _ = gdi.NewProc("CreateSolidBrush").Call(0xf5f4f2)
		dpi, _, _ := user32.NewProc("GetDpiForWindow").Call(h)
		d.font, _, _ = gdi.NewProc("CreateFontW").Call(uintptr(-int(23*dpi/96)), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Microsoft YaHei UI"))))
		if d.font != 0 {
			ui.send(loginHeading, 0x30, d.font, 1)
		}
		ui.send(loginPassword, 0xc5, 1024, 0)
		ui.send(loginUser, 0xc5, 256, 0)
		if d.server == "" {
			ui.send(loginServer, 0xc5, 259, 0)
		}
		a, err := readAccount(slot)
		if err == nil && (d.server == "" || a.Server == d.server) {
			if d.server == "" {
				ui.label(loginServer, a.Server)
			}
			ui.label(loginUser, a.User)
			ui.label(loginPassword, a.Password)
		} else if errors.Is(err, os.ErrNotExist) {
			user32.NewProc("ShowWindow").Call(ui.ctrl(accountForget), 0)
		} else {
			ui.label(loginStatus, "无法读取原账号，请重新填写。")
		}
		e.ready = true
		return 1
	case 0x14: // WM_ERASEBKGND, behind the borderless native edit controls
		if e.background == 0 {
			return 0
		}
		var r paintRect
		user32.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&r)))
		user32.NewProc("FillRect").Call(w, uintptr(unsafe.Pointer(&r)), e.background)
		for _, id := range []uintptr{loginServer, loginUser, loginPassword} {
			if id == loginServer && d.server != "" {
				continue
			}
			user32.NewProc("GetWindowRect").Call(ui.ctrl(id), uintptr(unsafe.Pointer(&r)))
			user32.NewProc("MapWindowPoints").Call(0, h, uintptr(unsafe.Pointer(&r)), 2)
			margin := (r.bottom - r.top) / 3
			r.left -= margin
			r.right += margin
			r.top -= margin
			r.bottom += margin
			border := uintptr(0xdedbd8)
			if focus, _, _ := user32.NewProc("GetFocus").Call(); focus == ui.ctrl(id) {
				border = 0xff9566
			}
			roundedAccountBox(w, r, 0xffffff, border, margin*2)
		}
		return 1
	case 0x138, 0x136:
		gdi.NewProc("SetBkMode").Call(w, 1)
		ink := uintptr(0x292625)
		if l == ui.ctrl(loginServer) || l == ui.ctrl(loginStatus) {
			ink = 0x75685d
		}
		gdi.NewProc("SetTextColor").Call(w, ink)
		return e.background
	case 0x2b:
		return drawAccountItem(l)
	case 0x82:
		if e.background != 0 {
			gdi.NewProc("DeleteObject").Call(e.background)
			e.background = 0
		}
	case 0x10:
		end(formCancel)
		return 1
	case 0x111:
		if w>>16 == 0x100 || w>>16 == 0x200 {
			user32.NewProc("InvalidateRect").Call(h, 0, 1)
			return 1
		}
		if w&0xffff == loginServer && w>>16 == 0x300 && e.ready && d.server == "" {
			ui.label(loginPassword, "")
			ui.label(loginUser, "")
			return 1
		}
		if w>>16 != 0 || !e.ready {
			return 0
		}
		switch w {
		case formCancel:
			end(formCancel)
		case loginReveal:
			e.shown = !e.shown
			mask := uintptr(0x25cf)
			label := "显示"
			if e.shown {
				mask = 0
				label = "隐藏"
			}
			ui.send(loginPassword, 0xcc, mask, 0)
			ui.label(loginReveal, label)
			user32.NewProc("InvalidateRect").Call(ui.ctrl(loginPassword), 0, 1)
		case accountForget:
			result, _, _ := user32.NewProc("MessageBoxW").Call(h, uintptr(unsafe.Pointer(wide("删除此线路保存在本机的用户名和密码？"))), uintptr(unsafe.Pointer(wide("退出账号"))), 0x134)
			if result != 6 {
				return 1
			}
			path, err := accountPath(slot)
			if err != nil || os.Remove(path) != nil {
				ui.label(loginStatus, "无法删除本地账号。")
				return 1
			}
			end(formSave)
		case formSave:
			server, ok := formText(ui.ctrl(loginServer))
			if !ok || !validVPNServer(server) || (d.server != "" && server != d.server) {
				ui.label(loginStatus, "请填写有效的服务器地址。")
				return 1
			}
			user, u := formText(ui.ctrl(loginUser))
			password, p := formText(ui.ctrl(loginPassword))
			a := savedAccount{server, user, password}
			if !u || !p || !a.valid() {
				ui.label(loginStatus, "请填写用户名和密码。")
				return 1
			}
			if tray.quitting || !tray.canStart() || !d.lineCurrent() {
				ui.label(loginStatus, "线路已变化，请重新打开账号。")
				return 1
			}
			if saveAccount(slot, a) != nil {
				ui.label(loginStatus, "保存失败，请检查本机存储。")
				return 1
			}
			end(formSave)
		}
		return 1
	}
	return 0
}

func roundedAccountBox(dc uintptr, r paintRect, fill, border uintptr, radius int32) {
	brush, _, _ := gdi.NewProc("CreateSolidBrush").Call(fill)
	pen, _, _ := gdi.NewProc("CreatePen").Call(0, 1, border)
	oldBrush, _, _ := gdi.NewProc("SelectObject").Call(dc, brush)
	oldPen, _, _ := gdi.NewProc("SelectObject").Call(dc, pen)
	gdi.NewProc("RoundRect").Call(dc, uintptr(r.left), uintptr(r.top), uintptr(r.right), uintptr(r.bottom), uintptr(radius), uintptr(radius))
	gdi.NewProc("SelectObject").Call(dc, oldPen)
	gdi.NewProc("SelectObject").Call(dc, oldBrush)
	gdi.NewProc("DeleteObject").Call(pen)
	gdi.NewProc("DeleteObject").Call(brush)
}
func drawAccountItem(ptr uintptr) uintptr {
	if ptr == 0 {
		return 0
	}
	var item struct {
		kind, id, index, action, state uint32
		hwnd, dc                       uintptr
		r                              paintRect
		data                           uintptr
	}
	copyGatewayBytes.Call(uintptr(unsafe.Pointer(&item)), ptr, unsafe.Sizeof(item))
	dc, r := item.dc, item.r
	if item.id == accountBadge {
		if r.right <= 0 || r.right > 1000 || r.bottom <= 0 || r.bottom > 1000 {
			return 0
		}
		size := int(r.bottom)
		s := surface{w: int(r.right), h: size, scale: float64(size) / 40, pix: make([]uint32, int(r.right)*size), dc: dc}
		for i := range s.pix {
			s.pix[i] = 0xf2f4f5
		}
		s.round(0, 0, 40, 40, 11, func(x, y float64) uint32 { return blend(0x406f76, 0x1c3039, (x+y)/80) })
		s.circle(17, 15, 4, 0xffffff)
		s.round(10, 21, 14, 6, 3, solid(0xffffff))
		s.circle(28, 20, 3, 0xffffff)
		s.circle(28, 20, 1.3, 0x29505a)
		s.line(28, 22, 28, 28, 1.7, 0xffffff)
		s.line(26, 27, 28, 27, 1.6, 0xffffff)
		s.flush()
		return 1
	}
	fill, ink := uintptr(0xe7e5e3), uintptr(0x282523)
	if item.id == formSave {
		fill, ink = 0xf87900, 0xffffff
	}
	if item.id == loginReveal {
		fill = 0xf5f4f2
	}
	if item.state&1 != 0 {
		fill = 0xbfa991
	}
	roundedAccountBox(dc, r, fill, fill, r.bottom-r.top)
	gdi.NewProc("SetBkMode").Call(dc, 1)
	gdi.NewProc("SetTextColor").Call(dc, ink)
	label, _ := formText(item.hwnd)
	user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(wide(label))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x25)
	if item.state&16 != 0 {
		r.left += 5
		r.right -= 5
		r.top += 4
		r.bottom -= 4
		user32.NewProc("DrawFocusRect").Call(dc, uintptr(unsafe.Pointer(&r)))
	}
	return 1
}
