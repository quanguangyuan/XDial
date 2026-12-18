package main

import (
	"runtime"
	"testing"
)

func TestTraySelfCheckMenu(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	saved := tray
	defer func() { tray = saved }()
	tray.previewLocked = true
	if runTray(trayOptions{dir: "forbidden"}, true) != errPreflight {
		t.Fatal("self-check accepted a store")
	}
	if checkPreviewWindow() != errPreflight {
		t.Fatal("self-check passed without a window")
	}
	if !checkPreviewMenu() {
		t.Fatal("native menu mismatch")
	}
}
