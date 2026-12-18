package main

import (
	"bytes"
	"golang.org/x/sys/windows"
	"os"
	"runtime"
	"testing"
	"unsafe"
)

func TestHomeEditorWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t.Setenv("LocalAppData", t.TempDir())
	old, prev := tray, loginWindow
	defer func() { tray, loginWindow = old, prev }()
	tray.trayView = trayView{}
	tray.quitting = false
	slot := (systemSelection{}).slot()
	path, err := accountPath(slot)
	if err != nil || !bytes.HasPrefix([]byte(path), []byte(os.Getenv("LocalAppData"))) {
		t.Fatal("test isolation")
	}
	var instance windows.Handle
	if windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance) != nil {
		t.Fatal("instance")
	}
	d := &loginDialog{editor: &accountEditor{}}
	loginWindow = d
	tpl := d.template()
	h, _, e := user32.NewProc("CreateDialogIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&tpl[0])), 0, loginCallback, 0)
	if h == 0 {
		t.Fatal(e)
	}
	defer func() {
		user32.NewProc("DestroyWindow").Call(h)
		if d.font != 0 {
			gdi.NewProc("DeleteObject").Call(d.font)
		}
	}()
	ui := settingsDialog{hwnd: h}
	if ui.ctrl(loginSystem) != 0 || ui.ctrl(loginSceneVPN) != 0 || ui.ctrl(loginLine) != 0 || ui.ctrl(loginPassword) == 0 {
		t.Fatal("wrong account controls")
	}
	a := savedAccount{"example.test:443", "synthetic", "  test-only-secret  "}
	ui.label(loginServer, a.Server)
	ui.label(loginUser, a.User)
	ui.label(loginPassword, a.Password)
	ui.label(loginServer, "other.test")
	if v, _ := formText(ui.ctrl(loginPassword)); v != "" {
		t.Fatal("redirected draft")
	}
	ui.label(loginServer, a.Server)
	ui.label(loginUser, a.User)
	ui.label(loginPassword, a.Password)
	loginProc(h, 0x111, formSave, 0)
	if d.pending != nil || d.child != nil || d.web != nil {
		t.Fatal("saved and connected")
	}
	got, err := readAccount(slot)
	if err != nil || got != a {
		t.Fatal("DPAPI round trip")
	}
	data, err := os.ReadFile(path)
	if err != nil || bytes.Contains(data, []byte(a.Password)) {
		t.Fatal("unprotected")
	}
	if _, err = accountCrypt(data, accountSlot("other", systemSelection{}), false); err == nil {
		t.Fatal("slot substitution")
	}
}
