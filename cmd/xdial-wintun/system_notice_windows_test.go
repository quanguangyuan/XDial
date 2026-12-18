package main

import (
	"crypto/rand"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// Manual-reset events stand in for a process and its lifecycle. No worker,
// shell notification or authentication is needed to exercise the renderer.
func TestSystemNoticeSignals(t *testing.T) {
	var parent, worker traySession
	defer parent.close()
	defer worker.close()
	id := systemSignalID(rand.Text(), "gateway.example.invalid")
	if err := parent.create(id); err != nil {
		t.Fatal(err)
	}
	if err := worker.signals(id, false); err != nil {
		t.Fatal(err)
	}
	var err error
	parent.proc, err = windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want systemNotice) {
		t.Helper()
		if got := parent.systemNotice(false); got != want {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	set := func(h windows.Handle) {
		t.Helper()
		if err := windows.SetEvent(h); err != nil {
			t.Fatal(err)
		}
	}
	check(noticeWaiting)
	set(worker.verified)
	set(parent.focus)
	check(noticeWaiting)
	if !worker.takeFocus() {
		t.Fatal("status consumed focus")
	}
	set(worker.starting)
	check(noticeConnecting)
	set(worker.ready)
	check(noticeOnline)
	if parent.systemNotice(true) != noticeStopping {
		t.Fatal("closing retained ready")
	}
	missing := parent
	missing.failed = 0
	if missing.systemNotice(false) != noticeUnknown {
		t.Fatal("invalid event retained ready")
	}
	for _, tc := range []struct {
		h windows.Handle
		n systemNotice
	}{
		{worker.failed, noticeFailed}, {worker.restored, noticeEnded}, {worker.stopping, noticeStopping}, {parent.stop, noticeStopping}, {parent.proc, noticeStopping},
	} {
		set(tc.h)
		check(tc.n)
		if err := windows.ResetEvent(tc.h); err != nil {
			t.Fatal(err)
		}
	}
	set(worker.restored)
	set(worker.ready)
	check(noticeEnded)
	set(parent.stop)
	check(noticeStopping)
}

func TestSystemNoticeTrayIsolation(t *testing.T) {
	old, prev := tray, loginWindow
	defer func() { tray, loginWindow = old, prev }()
	tray.options = trayOptions{}
	tray.phase = trayFailed
	tray.idleIcon, tray.onlineIcon = 11, 22
	loginWindow = nil
	base := trayNotification()
	d := loginDialog{server: "gateway.example.invalid", scoped: true}
	loginWindow = &d
	for _, state := range []systemNotice{noticeWaiting, noticeConnecting, noticeOnline, noticeFailed, noticeEnded, noticeStopping, noticeUnknown, noticeCleanup} {
		d.notice = state
		n := trayNotification()
		tip := windows.UTF16ToString(n.Tip[:])
		if !strings.Contains(tip, state.title(true)) || strings.Contains(tip, d.server) || (n.Icon == 22) != (state == noticeOnline) || tray.phase != trayFailed {
			t.Fatal("wrong tray status", state)
		}
	}
	loginWindow = nil
	if got := trayNotification(); got != base {
		t.Fatal("stale VPN notification after close")
	}
}
