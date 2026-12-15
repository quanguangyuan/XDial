package main

import (
	"fmt"
	"net"
	"net/netip"
	"strings"

	"golang.org/x/sys/windows"
)

// Pin the interface observed on entry to F2 across the modal confirmation.
// The elevated worker independently monitors its original route and transport.
func switchInterface(target netip.Prefix) string {
	if !target.IsValid() || !target.Addr().Is4() || target.Bits() != 32 {
		return ""
	}
	var idx uint32
	if windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: target.Addr().As4()}, &idx) != nil {
		return ""
	}
	nic, err := net.InterfaceByIndex(int(idx))
	if err != nil || !strings.HasPrefix(nic.Name, "XDial-") || !ownsRoute(nic.Name, target) {
		return ""
	}
	return nic.Name
}
func (s traySession) rechecking() bool {
	r, e := windows.WaitForSingleObject(s.checking, 0)
	return e != nil || r != uint32(windows.WAIT_TIMEOUT)
}
func (s traySession) readyToSelect() bool {
	if s.proc == 0 || s.ready == 0 || s.stop == 0 || s.stopped() || s.rechecking() {
		return false
	}
	r, e := windows.WaitForSingleObject(s.ready, 0)
	return e == nil && r == windows.WAIT_OBJECT_0
}

type previewSelection struct{ text string }

func (s *previewSelection) Text() (string, error)  { return s.text, nil }
func (s *previewSelection) Save(text string) error { s.text = text; return nil }

// Called with the menu guard held. Cancellation just discards the proposal.
func onlineSceneMenu() {
	c, view, session, options := tray.catalog, tray.trayView, tray.session, tray.options
	preview := previewOnly()
	iface := ""
	if !preview {
		iface = switchInterface(options.target)
	}
	live := func() bool {
		if tray.quitting || tray.phase != trayOnline || tray.since != view.since || tray.session != session || tray.options != options || tray.catalog.revision != c.revision {
			return false
		}
		if preview {
			return session == (traySession{})
		}
		return iface != "" && session.readyToSelect() && switchInterface(options.target) == iface
	}
	if !live() {
		showError(errSwitchExpired)
		return
	}
	items := []menuItem{{title: "仅同一 VPN 可保留连接 · 不应用完整分流", disabled: true}, {}}
	for i, sc := range c.scenes {
		status := "同一线路"
		_, err := c.proposeSwitch(view, sc.id)
		switch err {
		case errSwitchLogin:
			status = "需重新登录"
		case errSwitchUnavailable:
			status = "无可用 VPN"
		case errSwitchExpired:
			status = "仅供查看"
		}
		items = append(items, menuItem{title: fmt.Sprintf("%d. %s · %s", i+1, sc.name, status), checked: sc.id == c.active})
	}
	i := pick(items) - 2
	if i < 0 {
		return
	}
	sc := c.scenes[i]
	if sc.id == c.active && !c.automatic {
		return
	}
	if !live() {
		showError(errSwitchExpired)
		return
	}
	proposal, err := c.proposeSwitch(view, sc.id)
	targetLine := c.line(sc.vpnID).name
	if targetLine == "" {
		targetLine = "无"
	}
	detail := fmt.Sprintf("当前　%s · %s\n目标　%d. %s · %s\n%s\n", previewLabel(c.scene(c.active).name), previewLabel(c.selected().name), i+1, previewLabel(sc.name), previewLabel(targetLine), c.summary(sc))
	if err != nil {
		message("场景比较", detail+"\n"+err.Error(), 0x40)
		return
	}
	detail += "保留线路　" + previewLabel(c.selected().name) + "\n\n"
	if preview {
		detail += "仅更改内存示例，没有真实连接。"
	} else {
		detail += "仅保存场景选择，保留现有单目标隧道。不会重新登录或应用完整分流。"
	}
	if c.automatic {
		detail += "手动选择将关闭自动模式。"
	}
	if !message("确认选择此场景？", detail, 0x134) {
		return
	}
	if !live() {
		showError(errSwitchExpired)
		return
	}
	sample := &previewSelection{text: tray.sample}
	var store selectionStore = sample
	if !preview {
		store, err = loadStore(options.dir)
		if err != nil {
			showError(errLibrary)
			return
		}
	}
	updated, err := proposal.confirm(c, view, store, live)
	if err != nil {
		showError(err)
		return
	}
	if preview {
		tray.sample = sample.text
	}
	tray.catalog = updated
	resetWifi()
}
