package main

import (
	"crypto/rand"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestSystemFocusSignals(t *testing.T) {
	var other traySession
	defer other.close()
	if err := other.create(rand.Text()); err != nil || other.focus != 0 {
		t.Fatal("single-host signal changed", err)
	}
	for _, server := range []string{"", "gateway.example.invalid", "gateway.example.invalid\n10.1.2.0/24"} {
		id := systemSignalID(rand.Text(), server)
		var parent, worker traySession
		if err := parent.create(id); err != nil {
			t.Fatal(err)
		}
		if err := worker.signals(id, false); err != nil {
			t.Fatal(err)
		}
		if worker.takeFocus() || windows.SetEvent(worker.focus) == nil {
			t.Fatal("worker should only consume requests")
		}
		if windows.SetEvent(parent.focus) != nil || windows.SetEvent(parent.focus) != nil || !worker.takeFocus() || worker.takeFocus() {
			t.Fatal("expected one request")
		}
		for _, h := range []windows.Handle{worker.stop, worker.resume} {
			if got, err := windows.WaitForSingleObject(h, 0); err != nil || got != uint32(windows.WAIT_TIMEOUT) {
				t.Fatal("request changed stop or resume")
			}
		}
		worker.close()
		parent.close()
		if h, err := windows.OpenEvent(windows.SYNCHRONIZE, false, eventKey(id, "focus")); err == nil {
			windows.CloseHandle(h)
			t.Fatal("leaked focus event")
		}
	}
}

// Hidden dialogs only. A waitable event stands in for the child process, so
// there is no worker launch, foreground transfer or call to a real login.
func TestSystemFocusHiddenWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	old, previous := tray, loginWindow
	defer func() { tray, loginWindow = old, previous }()
	tray.quitting = false
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance); err != nil {
		t.Fatal(err)
	}
	c, lib := sceneComparisonFixture(t, false)
	review, err := c.reviewSceneLogin(c.settingsRows(settingsScenes)[0], lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []loginDialog{{}, review.dialog()} {
		loginWindow = &d
		tpl := d.template()
		h, _, e := user32.NewProc("CreateDialogIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&tpl[0])), 0, loginCallback, 0)
		if h == 0 {
			t.Fatal(e)
		}
		ui := settingsDialog{hwnd: h}
		visible := func(id uintptr) bool {
			style, _, _ := user32.NewProc("GetWindowLongW").Call(ui.ctrl(id), ^uintptr(15))
			return style&0x10000000 != 0
		}
		if dialogTarget(h) != h || visible(loginReturn) {
			t.Fatal("unexpected initial target or button")
		}
		user32.NewProc("EnableWindow").Call(h, 0)
		if dialogTarget(h) != 0 {
			t.Fatal("disabled window selected")
		}
		user32.NewProc("EnableWindow").Call(h, 1)
		var child traySession
		if err := child.create(systemSignalID(rand.Text(), d.server)); err != nil {
			t.Fatal(err)
		}
		child.proc, err = windows.CreateEvent(nil, 1, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		d.child = &child
		d.finished = true
		d.showSystemParent()
		if d.notice != noticeWaiting || windows.SetEvent(child.starting) != nil {
			t.Fatal("missing initial notice")
		}
		d.pollSystem()
		if d.notice != noticeConnecting || windows.SetEvent(child.ready) != nil {
			t.Fatal("missing connection progress")
		}
		d.pollSystem()
		if title, ok := formText(ui.ctrl(loginHeading)); !ok || title != noticeOnline.title(d.scoped) {
			t.Fatal("wrong online status")
		}

		if !visible(loginReturn) || !visible(formCancel) || visible(loginSystem) || visible(loginSceneVPN) {
			t.Fatal("incorrect stop window")
		}
		loginProc(h, 0x111, loginReturn, 0)
		if !child.takeFocus() || child.takeFocus() || child.stopped() {
			t.Fatal("button failed")
		}
		if err := windows.SetEvent(child.restored); err != nil {
			t.Fatal(err)
		}
		d.pollSystem()
		if d.notice != noticeEnded {
			t.Fatal("disconnect left stale ready")
		}
		d.recall()
		if !child.takeFocus() || child.stopped() {
			t.Fatal("disconnect details unavailable")
		}
		d.check = &sceneCheckDialog{hwnd: h}
		d.recall()
		d.check = nil
		if child.takeFocus() {
			t.Fatal("interrupted lookup")
		}
		d.requestClose()
		loginProc(h, 0x111, loginReturn, 0)
		d.recall()
		if d.notice != noticeStopping || !child.stopped() || child.requestFocus() || child.takeFocus() || d.pending != nil {
			t.Fatal("stop should win")
		}
		child.close()
		user32.NewProc("DestroyWindow").Call(h)
		if d.font != 0 {
			gdi.NewProc("DeleteObject").Call(d.font)
		}
	}
}
