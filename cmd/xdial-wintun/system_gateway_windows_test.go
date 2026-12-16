package main

import (
	"crypto/rand"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Exercise the mapping and event binding in a separate ordinary test process.
// No worker launch, UAC, credentials, adapter, or login is involved.
func TestSystemGatewayWindows(t *testing.T) {
	const server = "lab-gateway.example.test:8443\n10.1.2.0/24"
	if flag.NArg() == 1 {
		var receiver traySession
		defer receiver.close()
		var err error
		receiver.proc, err = windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(os.Getppid()))
		if err != nil {
			t.Fatal(err)
		}
		if got, e := receiver.acceptGateway(flag.Arg(0), true); e != nil || got != server {
			t.Fatal("gateway copy failed", e)
		}
		return
	}
	id := fmt.Sprintf("%d-%s", os.Getpid(), rand.Text())
	var sender, duplicate, manual traySession
	defer sender.close()
	defer duplicate.close()
	defer manual.close()
	args, e := sender.systemArgs(id, server)
	if e != nil || args != "-system-line-worker "+id || strings.Contains(args, "lab-gateway") || strings.Contains(args, "10.1.2.") {
		t.Fatal("selected gateway launch", e)
	}
	if e = sender.create(systemSignalID(id, server)); e != nil {
		t.Fatal(e)
	}
	if duplicate.offerGateway(id, "other.example.test") == nil {
		t.Fatal("existing mapping overwritten")
	}
	if args, e = manual.systemArgs(id, ""); e != nil || manual.gateway != 0 || args != "-system-worker "+id {
		t.Fatal("manual mode changed")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestSystemGatewayWindows$", "-test.timeout=15s", "--", id)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, out)
	}
	if r, _ := windows.WaitForSingleObject(sender.verified, 0); r != windows.WAIT_OBJECT_0 {
		t.Fatal("missing acknowledgement")
	}
	sender.releaseGateway()
	if _, e := readGateway(id); e == nil {
		t.Fatal("mapping survived acknowledgement")
	}
	if e := duplicate.offerGateway(id, "other.example.test"); e != nil {
		t.Fatal(e)
	}
	var reader traySession
	defer reader.close()
	reader.proc, e = windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(os.Getpid()))
	if e != nil {
		t.Fatal(e)
	}
	if _, e := reader.acceptGateway(id, true); e == nil {
		t.Fatal("different endpoint accepted")
	}
}

func TestSystemGatewayHiddenWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := loginDialog{server: "gateway.example.test:8443", system: &traySession{}}
	loginWindow = &d
	defer func() { loginWindow = nil }()
	tpl := d.template()
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance); err != nil {
		t.Fatal(err)
	}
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
	style, _, _ := user32.NewProc("GetWindowLongW").Call(ui.ctrl(loginServer), ^uintptr(15))
	if value, ok := formText(ui.ctrl(loginServer)); !ok || value != d.server || style&0x800 == 0 || ui.ctrl(loginSystem) != 0 || ui.ctrl(loginSceneVPN) != 0 {
		t.Fatal("gateway must be pinned")
	}
	for _, id := range []uintptr{loginUser, loginPassword} {
		if value, ok := formText(ui.ctrl(id)); !ok || value != "" {
			t.Fatal("prefilled account")
		}
	}
	if d.pending != nil || d.web != nil {
		t.Fatal("unexpected login")
	}
}
