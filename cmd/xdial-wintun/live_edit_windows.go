package main

var live liveEdits

// liveConnected reports a connected home session whose plan is fixed.
func liveConnected() bool { return tray.live && tray.phase == trayOnline && tray.homeSession }

// noteLiveEdit runs after a save while connected. It never touches the
// session; it only records whether a reconnect would run something else.
func noteLiveEdit() {
	if !liveConnected() {
		return
	}
	lib, err := currentLibrary()
	if err != nil {
		return
	}
	if live.observe(lib) {
		notifyUser(true, livePendingTitle, livePendingHint+"。可在托盘菜单选择「应用修改并重连」。")
	}
	refreshTray()
}

// livePending is the state the tray, home panel and settings show.
func livePending() bool { return liveConnected() && live.pending }

// applyLiveEdits is the Mac 应用并重连: disconnect, then dial the saved
// configuration once the adapter cleanup is confirmed.
func applyLiveEdits() {
	if !livePending() || tray.quitting {
		return
	}
	live.reconnect = true
	stopTray()
	refreshTray()
}

// pollLiveRedial dials after a requested apply. A failed cleanup, a
// quitting tray or an open editor drops the request; nothing retries.
func pollLiveRedial() bool {
	if !live.reconnect || tray.homeSession {
		return false
	}
	if tray.menu || loginWindow != nil || formDraft != nil {
		return true
	}
	live.reconnect = false
	if tray.quitting || tray.phase != trayIdle || !homeMode() {
		return true
	}
	recoveryStop()
	if dialHome(false) == nil {
		recoveryManual()
	}
	refreshTray()
	return true
}

// liveSettingsNote labels the settings window while connected.
func liveSettingsNote() string {
	switch {
	case livePending():
		return livePendingTitle
	case liveConnected():
		return liveEditNote
	}
	return "连接期间只读"
}
