package main

import (
	"os"
	"time"
	"unsafe"
)

var home homePanel
var dialTicking bool

func animateDial(now time.Time, phase trayPhase) {
	var animations int32 = 1
	if !dialTicking {
		user32.NewProc("SystemParametersInfoW").Call(0x1042, 0, uintptr(unsafe.Pointer(&animations)), 0)
	}
	active := home.wheel.tick(now, phase, animations == 0)
	if active && !dialTicking {
		timer, _, _ := user32.NewProc("SetTimer").Call(tray.hwnd, 2, 33, 0)
		dialTicking = timer != 0
	}
	if !active && dialTicking {
		stopDialClock()
	}
}
func stopDialClock() { user32.NewProc("KillTimer").Call(tray.hwnd, 2); dialTicking = false }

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
	// A proxy-only scene connects without any account.
	if tray.catalog.proxySelection().scene != "" {
		account, sub = "无需账号", "当前场景只用直连和代理线路"
	}
	animateDial(time.Now(), view.phase)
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
		quitMenu()
		return
	case (x-264)*(x-264)+(y-129)*(y-129) <= 62*62:
		homeDial()
		return
	case y >= 212 && y < 247 && x >= 253:
		if !tray.canStart() {
			showError(errLocked)
			return
		}
		if !c.automatic && !confirmAutomatic() {
			return
		}
		if e := applyChange(catalogEdit{op: "automatic", enabled: !c.automatic, autoConsent: true}); e != nil {
			showError(e)
			return
		}
		resetWifi()
		wifi.armed = !c.automatic
	case y >= 249 && y < 309 && x >= 16 && x < 344:
		home.expanded = !home.expanded
		home.offset = 0
		home.details = false
	case home.expanded && y >= 317 && y < 317+55*home.rows(c) && x >= 16 && x < 344:
		sc := c.scenes[(home.offset+(y-317)/55)%len(c.scenes)]
		if sc.id != c.active || c.automatic {
			if sceneEntryAction(true, tray.trayView, false) == sceneDisconnectFirst {
				message("切换场景", errSceneConnected.Error(), 0x40)
				return
			}
			changeOnce(catalogEdit{op: "select", id: sc.id})
		}
		home.expanded = false
	case y >= a && y < a+58:
		showAccount()
		return
	case home.detailsLink(c, y):
		if tray.phase == trayOnline {
			showConnectionDetails()
		}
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
