package main

import (
	"fmt"
	"github.com/kafeifei/xdial/core/windowsdesktop"
	"golang.org/x/sys/windows"
	"math"
	"unsafe"
)

const (
	idSummary = 40 + iota
	idSettings
	idMore
	idAuto
	idAccount
)

var expanded bool
var widgets = map[uintptr]windows.Handle{}
var lastOutcome windowsdesktop.Outcome

func makeV7Controls(h uintptr) {
	add := func(id uintptr, label string, x, y, w, hg int32) {
		createChild(h, "BUTTON", label, x, y, w, hg, id)
		widgets[id] = lastChild
	}
	add(idSettings, "设置：查看当前配置", 284, 10, 26, 26)
	add(idMore, "更多：状态详情、刷新与退出", 320, 10, 26, 26)
	add(idDial, "连接", 201, 66, 127, 127)
	desktop.dial = lastChild
	add(idAuto, "自动选择不可用", 268, 216, 76, 28)
	add(idSummary, "当前场景", 16, 249, 328, 61)
	for slot := range desktop.rows {
		add(idScene+uintptr(slot), "", 16, 315+int32(slot)*32, 328, 30)
		desktop.rows[slot] = lastChild
	}
	add(idPage, "下一页", 260, 315, 84, 30)
	desktop.pageButton = lastChild
	add(idAccount, "账号", 16, 354, 328, 61)
}
func activeScene() windowsdesktop.Scenario {
	for _, v := range desktop.drawn.Scenarios {
		if v.Active {
			return v
		}
	}
	return windowsdesktop.Scenario{}
}
func extraHeight() int {
	if !expanded {
		return 0
	}
	n := len(desktop.drawn.Scenarios)
	return 32*min(n, 6) + int(boolWord(n > 6))*32
}
func info(title, msg string) {
	modalDepth++
	defer func() { modalDepth-- }()
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(msg)
	user32.NewProc("MessageBoxW").Call(uintptr(desktop.hwnd), uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x40)
}
func v7Command(id uintptr) bool {
	switch id {
	case idSummary:
		expanded = !expanded
		applyV7(desktop.drawn, lastOutcome)
		layoutPanel()
	case idSettings:
		info("当前配置", "场景来自本机 Profile 配置库。当前为手动选择；Windows 桌面尚不支持自动选择或编辑账号。")
	case idMore:
		menu, _, _ := procCreateMenu.Call()
		if menu == 0 {
			return true
		}
		defer procDestroyMenu.Call(menu)
		modalDepth++
		defer func() { modalDepth-- }()
		for i, l := range []string{"查看状态详情", "刷新状态", "退出 XDial"} {
			p, _ := windows.UTF16PtrFromString(l)
			procAppendMenu.Call(menu, 0, uintptr(i+1), uintptr(unsafe.Pointer(p)))
		}
		var r paintRect
		user32.NewProc("GetWindowRect").Call(uintptr(widgets[idMore]), uintptr(unsafe.Pointer(&r)))
		choice, _, _ := procTrackMenu.Call(menu, tpmReturnCmd|tpmNoNotify, uintptr(r.left), uintptr(r.bottom), 0, uintptr(desktop.hwnd), 0)
		switch choice {
		case 1:
			status, detail := windowsdesktop.Present(desktop.drawn, lastOutcome)
			info("状态详情", status+"\n"+detail)
		case 2:
			startRefresh()
		case 3:
			handleCommand(idExit)
		}
	case idAccount:
		v := activeScene()
		if v.AccountName != "" {
			info("账号信息", v.AccountName+"\n"+v.AccountUser)
		}
	case idAuto:
		return true
	default:
		return false
	}
	return true
}
func applyV7(view windowsdesktop.View, out windowsdesktop.Outcome) {
	old := extraHeight()
	desktop.drawn = view
	lastOutcome = out
	if desktop.page*6 >= len(view.Scenarios) {
		desktop.page = 0
	}
	dy := int32(extraHeight())
	bounds[widgets[idAccount]] = paintRect{16, 354 + dy, 328, 61}
	bounds[desktop.pageButton] = paintRect{260, 315 + int32(min(6, len(view.Scenarios)))*32, 84, 30}
	for id, h := range widgets {
		visible, enabled := true, true
		label := ""
		switch {
		case id == idAuto:
			enabled = false
		case id == idAccount:
			label = activeScene().AccountName
			if label == "" {
				label = "未配置 VPN 账号"
				enabled = false
			}
		case id == idSummary:
			label = "场景：" + activeScene().Name
			enabled = len(view.Scenarios) > 1 && !out.Pending
		case id == idDial:
			label = view.ActionText()
			enabled = !out.Pending && (view.CanDisconnect() || view.CanConnect())
		case id == idPage:
			visible = expanded && len(view.Scenarios) > 6
		case id >= idScene && id < idScene+6:
			index := desktop.page*6 + int(id-idScene)
			visible = expanded && index < len(view.Scenarios)
			if visible {
				label = view.Scenarios[index].Name
				enabled = !out.Pending && !view.CleanupRequired && !view.Scenarios[index].Active
			}
		}
		if label != "" {
			setText(h, label)
		}
		user32.NewProc("EnableWindow").Call(uintptr(h), boolWord(enabled))
		show := uintptr(0)
		if visible {
			show = 4 // SW_SHOWNOACTIVATE: changing a child must preserve panel activation.
		}
		procShowWindow.Call(uintptr(h), show)
		user32.NewProc("InvalidateRect").Call(uintptr(h), 0, 1)
	}
	if old != extraHeight() && panelVisible() {
		layoutPanel()
	}
	user32.NewProc("InvalidateRect").Call(uintptr(desktop.hwnd), 0, 1)
	updateTray("XDial · " + view.StatusText())
}
func drawV7Item(p uintptr) bool {
	if p == 0 {
		return false
	}
	d := (*drawItem)(unsafe.Pointer(p))
	h, ok := widgets[uintptr(d.id)]
	if !ok {
		return false
	}
	drawV7(d.dc, uintptr(d.id), bounds[h], d.state&16 != 0)
	return true
}
func drawV7(dc, id uintptr, b paintRect, focus bool) {
	scale := float64(panelDPI) / 96
	s := surface{dc: dc, ox: float64(b.left), oy: float64(b.top), scale: scale, w: int(scaled(b.right, panelDPI)), h: int(scaled(b.bottom, panelDPI))}
	if s.w <= 0 || s.h <= 0 {
		return
	}
	s.pix = make([]uint32, s.w*s.h)
	for i := range s.pix {
		s.pix[i] = 0xf0f3f4
	}
	dy := extraHeight()
	v := desktop.drawn
	sc := activeScene()
	var textCalls []func()
	txt := func(x, y, w, h, size, weight int, col uint32, str string) {
		textCalls = append(textCalls, func() { s.text(x, y, w, h, size, weight, col, str) })
	}
	dark := uint32(0x192a30)
	sub := uint32(0x536872)
	icon := uint32(0x506e79)
	card := func(y int) {
		s.round(16, float64(y), 328, 61, 16, solid(0xdce2e3))
		s.round(17, float64(y+1), 326, 59, 15, solid(0xf9fbfb))
		s.circle(46, float64(y+30), 16, 0xe4eaec)
	}
	if id == 0 || id == idDial {
		s.round(16, 50, 328, 157, 22, func(x, y float64) uint32 {
			return blend(0x285e62, 0x172d38, max(0, min(1, ((x-16)*328+(y-50)*110)/119684)))
		})
	}
	switch id {
	case 0:
		s.round(0, 0, 360, float64(423+dy), 17, solid(0xcbd3d6))
		s.round(1, 1, 358, float64(421+dy), 16, solid(0xf0f3f4))
		s.round(16, 50, 328, 157, 22, func(x, y float64) uint32 {
			return blend(0x285e62, 0x172d38, max(0, min(1, ((x-16)*328+(y-50)*110)/119684)))
		})
		txt(18, 8, 200, 32, 22, 700, 0x17262d, "XDial")
		status, hint := v.StatusText(), "点按拨盘"+v.ActionText()
		if !v.ServiceUp {
			status = "状态未知"
			hint = "服务未运行 · 暂不可连接"
		} else if !v.CleanupRequired && v.NetworkObserverFailed {
			hint = "无法读取网络状态"
		} else if !v.CleanupRequired && (v.Ingress == "unavailable" || v.IngressScope == "wfp-absent") {
			hint = "系统入口不可用"
		}
		if lastOutcome.Code != "" && !v.CleanupRequired {
			hint = "操作未完成 · 更多中查看详情"
		}
		txt(33, 100, 166, 38, 23, 650, 0xffffff, status)
		txt(33, 136, 168, 24, 13, 400, 0xe2ecec, hint)
		txt(17, 216, 200, 26, 14, 650, dark, "上网方式")
		txt(17, 322+dy, 200, 28, 14, 650, dark, "账号")
	case idDial:
		on := v.ServiceUp && !v.CleanupRequired && v.Desired && v.Phase == "connected" && v.Ingress == "ready" && v.IngressScope == "wfp"
		ring, disc, hole, hub, rim, stop := uint32(0x60757c), uint32(0x506670), uint32(0x354b55), uint32(0x60757d), uint32(0x8c9ca0), uint32(0x93a2a7)
		if on {
			ring, disc, hole, hub, rim, stop = 0x93afa2, 0x98b7a6, 0xf4f8f5, 0xa4bfaf, 0xcfdfd5, 0xf4f8f5
		}
		s.arc(264, 129, 61, 0, 360, 2, ring)
		s.circle(264, 129, 54, disc)
		for _, p := range [][2]float64{{283, 96.09}, {254.81, 92.13}, {231.77, 108.86}, {226.83, 136.90}, {242.75, 160.50}, {270.60, 166.42}} {
			s.circle(p[0], p[1], 8.6, hole)
		}
		s.circle(264, 129, 18.5, rim)
		s.circle(264, 129, 17.5, hub)
		s.arc(264, 129, 7, -45, 225, 1.9, 0xf7faf9)
		s.line(264, 121, 264, 128, 1.9, 0xf7faf9)
		s.line(286.4, 154.1, 294.2, 163.2, 10, stop)
	case idSettings, idMore:
		x := float64(b.left + 13)
		s.circle(x, 23, 13, 0xdce2e3)
		s.circle(x, 23, 12, 0xfafcfc)
		if id == idMore {
			for _, off := range []float64{-4, 0, 4} {
				s.circle(x+off, 23, 1.2, icon)
			}
		} else {
			s.arc(x, 23, 5, 0, 360, 2.1, icon)
			s.circle(x, 23, 1.65, icon)
			for k := 0; k < 8; k++ {
				t := float64(k) * math.Pi / 4
				s.line(x+5*math.Cos(t), 23+5*math.Sin(t), x+6.8*math.Cos(t), 23+6.8*math.Sin(t), 2.2, icon)
			}
		}
	case idAuto:
		txt(271, 218, 30, 24, 12, 400, sub, "自动")
		s.round(303, 221, 40, 19, 9.5, solid(0xc1cbce))
		s.circle(313, 230.5, 7.2, 0xfafcfc)
	case idSummary:
		card(249)
		s.arc(46, 279, 8, 0, 360, 1.5, icon)
		pts := [][2]float64{{40, 276}, {44, 278}, {46, 275}, {50, 276}, {48, 280}, {44, 281}, {46, 285}}
		for i := 1; i < len(pts); i++ {
			s.line(pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1], 1.1, icon)
		}
		name, detail := sc.Name, "手动选择 · 自动不可用"
		if name == "" {
			name = "尚未选择场景"
		}
		if sc.LineName != "" {
			detail = "默认线路：" + sc.LineName + " · 手动选择"
		}
		txt(74, 257, 232, 23, 14, 650, dark, name)
		txt(74, 279, 232, 22, 12, 400, sub, detail)
		if len(v.Scenarios) > 1 {
			dir := 1.
			if expanded {
				dir = -1
			}
			s.line(318, 279-2*dir, 322, 279+2*dir, 1.6, icon)
			s.line(322, 279+2*dir, 326, 279-2*dir, 1.6, icon)
		}
	case idAccount:
		y := float64(384 + dy)
		card(354 + dy)
		s.circle(46, y-4, 4, 0x516d78)
		for k := -7; k < 7; k++ {
			f := func(i int) float64 { return y + 2 + float64(i*i)/12 }
			s.line(float64(46+k), f(k), float64(47+k), f(k+1), 2.3, icon)
		}
		name, detail := sc.AccountName, sc.AccountUser
		if name == "" {
			name = "未配置账号"
			detail = "当前配置没有启用的 VPN 账号"
		} else {
			if detail == "" {
				detail = "未设置登录名"
			}
			s.line(320, y-4, 324, y, 1.5, icon)
			s.line(324, y, 320, y+4, 1.5, icon)
		}
		txt(74, 362+dy, 236, 23, 14, 650, dark, name)
		txt(74, 384+dy, 236, 22, 12, 400, sub, detail)
	case idPage:
		txt(int(b.left), int(b.top), 84, 30, 12, 500, sub, fmt.Sprintf("%d / %d  ›", desktop.page+1, (len(v.Scenarios)+5)/6))
	default:
		index := desktop.page*6 + int(id-idScene)
		if index >= 0 && index < len(v.Scenarios) {
			row := v.Scenarios[index]
			y := float64(b.top)
			s.round(16, y, 328, 30, 9, solid(0xdce2e3))
			s.round(17, y+1, 326, 28, 8, solid(0xf9fbfb))
			s.arc(34, y+15, 7, 0, 360, 1, icon)
			if row.Active {
				s.line(30, y+15, 33, y+18, 1.3, icon)
				s.line(33, y+18, 39, y+11, 1.3, icon)
			}
			txt(52, int(y), 274, 30, 13, 400, dark, row.Name)
		}
	}
	s.flush()
	for _, draw := range textCalls {
		draw()
	}
	if focus {
		rect := paintRect{2, 2, int32(s.w - 2), int32(s.h - 2)}
		user32.NewProc("DrawFocusRect").Call(dc, uintptr(unsafe.Pointer(&rect)))
	}
}
