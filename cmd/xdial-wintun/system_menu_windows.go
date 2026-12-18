package main

// The account dialog already owns the tray menu guard. Keep its nested popup
// local to this dialog, even when the account was opened from F10 settings.
func (d *loginDialog) canControlSystem() bool {
	return loginWindow == d && !tray.quitting && !d.closing && d.finished &&
		d.check == nil && d.child != nil && d.child.proc != 0 && d.hwnd != 0 &&
		dialogTarget(d.hwnd) == d.hwnd
}

func (d *loginDialog) systemTrayMenu(picker func(uintptr, []menuItem) int) {
	if d.trackingMenu || !d.canControlSystem() {
		return
	}
	child, owner := d.child, d.hwnd
	proc := child.proc
	status := child.systemNotice(false)
	items := status.menuItems(d.scoped)
	if len(items) == 0 {
		return
	}
	if d.sessionLabel != "" {
		items[0].title += "　" + d.sessionLabel
	}
	d.renderNotice(status)
	d.trackingMenu = true
	choice := picker(owner, items)
	d.trackingMenu = false
	// TrackPopupMenu pumps messages, including login timers and worker exit.
	// A cancelled login must never turn into a disconnect of a new session.
	if !d.canControlSystem() || d.hwnd != owner || d.child != child || child.proc != proc || child.systemNotice(false) != status {
		return
	}
	switch choice {
	case systemMenuReturn:
		d.recall()
	case systemMenuStop:
		d.requestClose()
	}
}
