package main

import (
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
	proposal, err := reviewOnlineScenes(c, view, preview, live, pick, sceneFilterSearch, showSwitchReview)
	if err != nil {
		showError(err)
		return
	}
	if proposal.to == "" {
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

func showSwitchReview(detail string, selectable bool) switchDecision {
	if !selectable {
		// MB_OKCANCEL | MB_ICONINFORMATION. There is no save action here.
		if messageResult("场景比较", detail+"\n\n确定返回原列表，取消退出比较。", 0x41) == 1 {
			return switchBack
		}
		return switchCancel
	}
	// MB_YESNOCANCEL | MB_ICONWARNING | MB_DEFBUTTON2. Enter returns to the list.
	switch messageResult("确认选择此场景？", detail+"\n\n选“是”确认选择，选“否”返回原列表，选“取消”退出比较。", 0x133) {
	case 6:
		return switchAccept
	case 7:
		return switchBack
	default:
		return switchCancel
	}
}
