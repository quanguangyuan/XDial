package main

import (
	"os"
	"time"
)

var home homePanel

func (s *surface) drawHome(view trayView, title, hint, status string) []panelText {
	account, sub := "VPN", "点击设置账号"
	sel := homeSelection()
	if l := tray.catalog.line(sel.line); l.name != "" {
		account = l.name
	}
	if path, e := accountPath(sel.slot()); e == nil {
		if _, e = os.Stat(path); e == nil {
			sub = "账号已保存"
		}
	}
	return s.homeView(home, tray.catalog, view, title, hint, status, account, sub, tray.traffic, time.Now())
}
func homeClick(x, y int) {
	if tray.menu || tray.quitting {
		return
	}
	c := tray.catalog
	a := home.accountY(c)
	switch {
	case y < 49 && x >= 271 && x < 307:
		showSettings()
		return
	case y < 49 && x >= 309:
		trayMenu()
		return
	case (x-264)*(x-264)+(y-129)*(y-129) <= 62*62:
		homeDial()
		return
	case y >= 212 && y < 247 && x >= 253:
		if !tray.canStart() {
			showError(errLocked)
			return
		}
		if !c.automatic && c.hasWifi && !message("自动选择场景", "仅在面板可见且断开时读取当前 Wi-Fi 名称，按匹配条件切换场景。Windows 可能请求位置权限。不会自动连接。", 0x134) {
			return
		}
		if e := applyChange(catalogEdit{op: "automatic", enabled: !c.automatic}); e != nil {
			showError(e)
			return
		}
		resetWifi()
		wifi.armed = !c.automatic && c.hasWifi
	case y >= 249 && y < 309 && x >= 16 && x < 344:
		home.expanded = !home.expanded
		home.offset = 0
		home.details = false
	case home.expanded && y >= 317 && y < 317+55*home.rows(c) && x >= 16 && x < 344:
		sc := c.scenes[(home.offset+(y-317)/55)%len(c.scenes)]
		if sc.id != c.active || c.automatic {
			if !tray.canStart() {
				showError(errLocked)
				return
			}
			changeOnce(catalogEdit{op: "select", id: sc.id})
		}
		home.expanded = false
	case y >= a && y < a+58:
		showAccount()
		return
	case y >= a+68:
		home.details = !home.details
		home.expanded = false
	default:
		return
	}
	layoutPanel()
	refreshTray()
}
