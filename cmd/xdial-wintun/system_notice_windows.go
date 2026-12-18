package main

import "golang.org/x/sys/windows"

// Wait-any returns the lowest signaled index. Exit, stop and terminal
// outcomes override a stale ready bit. Never consume focus or resume here.
func (s *traySession) systemNotice(closing bool) systemNotice {
	if closing {
		return noticeStopping
	}
	handles := []windows.Handle{s.proc, s.stop, s.stopping, s.restored, s.failed, s.ready, s.starting}
	result, err := windows.WaitForMultipleObjects(handles, false, 0)
	if err != nil {
		return noticeUnknown
	}
	switch result {
	case windows.WAIT_OBJECT_0, windows.WAIT_OBJECT_0 + 1, windows.WAIT_OBJECT_0 + 2:
		return noticeStopping
	case windows.WAIT_OBJECT_0 + 3:
		return noticeEnded
	case windows.WAIT_OBJECT_0 + 4:
		return noticeFailed
	case windows.WAIT_OBJECT_0 + 5:
		return noticeOnline
	case windows.WAIT_OBJECT_0 + 6:
		return noticeConnecting
	case uint32(windows.WAIT_TIMEOUT):
		return noticeWaiting
	default:
		return noticeUnknown
	}
}

func (d *loginDialog) renderNotice(n systemNotice) {
	if d.notice == n {
		return
	}
	if d.trackingMenu {
		user32.NewProc("EndMenu").Call()
	}
	d.notice = n
	ui := settingsDialog{hwnd: d.hwnd}
	info, hint, action := n.detail()
	ui.label(loginHeading, n.title(d.scoped))
	ui.label(loginElapsed, info)
	ui.label(loginTraffic, d.sessionLabel)
	ui.label(loginStatus, hint)
	ui.label(formCancel, action)
	ui.enable(loginReturn, n != noticeStopping && n != noticeCleanup)
	if loginWindow == d {
		refreshTray()
	}
}
