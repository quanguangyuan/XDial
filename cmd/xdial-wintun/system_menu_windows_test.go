package main

import (
	"crypto/rand"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Only local events and hidden dialogs. Never track a visible popup, run a
// worker, or send input to the desktop.
func TestSystemTrayMenuHiddenWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	old, previous, settings := tray, loginWindow, settingsWindow
	defer func() { tray, loginWindow, settingsWindow = old, previous, settings }()
	tray.menu, tray.quitting = true, false
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance); err != nil {
		t.Fatal(err)
	}
	c, lib := sceneComparisonFixture(t, false)
	r, err := c.reviewSceneLogin(c.settingsRows(settingsScenes)[0], lib)
	if err != nil {
		t.Fatal(err)
	}
	line, err := c.reviewLineLogin(c.settingsRows(settingsLines)[1], lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []loginDialog{{}, {server: r.selection.server, selection: r.selection}, r.dialog(), line.dialog()} {
		loginWindow = &d
		settingsWindow = nil
		if d.settingsEntry != nil {
			settingsWindow = &settingsDialog{busy: true}
			d.scoped = d.settingsEntry.page == settingsScenes
		}
		tpl := d.template()
		h, _, e := user32.NewProc("CreateDialogIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&tpl[0])), 0, loginCallback, 0)
		if h == 0 {
			t.Fatal(e)
		}
		blocked := func(uintptr, []menuItem) int { t.Fatal("unexpected or nested menu"); return -1 }
		d.systemTrayMenu(blocked)
		var child traySession
		if err := child.create(systemSignalID(rand.Text(), d.server)); err != nil {
			t.Fatal(err)
		}
		child.proc, err = windows.CreateEvent(nil, 1, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		d.child = &child
		d.systemTrayMenu(blocked)
		d.finished = true
		count := 0
		if d.scoped {
			count = r.count
		}
		label := d.selection.sessionLabel(c, count)
		if label == "" {
			t.Fatal("missing reviewed selection")
		}
		d.sessionLabel = label
		d.showSystemParent()
		ui := settingsDialog{hwnd: h}
		checkLabel := func() {
			t.Helper()
			if text, ok := formText(ui.ctrl(loginTraffic)); !ok || text != label {
				t.Fatal("lost session label", d.notice, text)
			}
		}
		checkLabel()
		for _, phase := range []systemNotice{noticeConnecting, noticeOnline, noticeFailed, noticeEnded, noticeUnknown, noticeStopping, noticeCleanup, noticeWaiting} {
			d.renderNotice(phase)
			checkLabel()
		}
		d.check = &sceneCheckDialog{}
		d.systemTrayMenu(blocked)
		d.check = nil
		user32.NewProc("EnableWindow").Call(h, 0)
		d.systemTrayMenu(blocked)
		user32.NewProc("EnableWindow").Call(h, 1)
		choose := func(choice int, during func()) {
			t.Helper()
			called := false
			d.systemTrayMenu(func(owner uintptr, items []menuItem) int {
				called = true
				if owner != h || !tray.menu || !items[0].disabled || items[0].title != d.notice.title(d.scoped)+"　"+label {
					t.Fatal("wrong owner or status")
				}
				d.systemTrayMenu(blocked)
				if during != nil {
					during()
				}
				return choice
			})
			if !called || !tray.menu || d.trackingMenu || tray.quitting {
				t.Fatal("menu guard changed")
			}
		}
		choose(-1, nil)
		choose(systemMenuStop, func() {
			if windows.SetEvent(child.ready) != nil {
				t.Fatal("ready")
			}
		})
		choose(systemMenuStop, func() { other := child; d.child = &other })
		d.child = &child
		if child.stopped() || d.closing || child.takeFocus() {
			t.Fatal("stale action executed")
		}
		choose(systemMenuReturn, nil)
		if !child.takeFocus() || child.stopped() {
			t.Fatal("return failed")
		}
		choose(systemMenuStop, func() {
			if windows.SetEvent(child.proc) != nil {
				t.Fatal("exit")
			}
		})
		if d.closing {
			t.Fatal("exit raced stop")
		}
		if windows.ResetEvent(child.proc) != nil {
			t.Fatal("reset")
		}
		stop := child.stop
		child.stop = 0
		choose(systemMenuStop, nil)
		checkLabel()
		if text, ok := formText(ui.ctrl(loginStatus)); !ok || !strings.Contains(text, "未能发送") || d.closing {
			t.Fatal("stop error hidden")
		}
		child.stop = stop
		choose(systemMenuStop, nil)
		if !d.closing || d.notice != noticeStopping || !child.stopped() || d.child != &child || tray.session != (traySession{}) {
			t.Fatal("did not wait for worker cleanup")
		}
		d.systemTrayMenu(blocked)
		checkLabel()
		child.close()
		user32.NewProc("DestroyWindow").Call(h)
		if d.font != 0 {
			gdi.NewProc("DeleteObject").Call(d.font)
		}
	}
}
