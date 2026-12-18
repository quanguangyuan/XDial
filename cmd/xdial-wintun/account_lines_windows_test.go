package main

import (
	"golang.org/x/sys/windows"
	"runtime"
	"testing"
	"unsafe"
)

// Only synthetic controls in a hidden dialog. No authentication, worker or profile access.
func TestAccountLinesHiddenWindows(t *testing.T) {
	for _, start := range []int{0, 3, -1} {
		checkAccountLinesDialog(t, start)
	}
}

func checkAccountLinesDialog(t *testing.T, start int) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	c := loginTestCatalog()
	scene := start == 0
	if start < 0 {
		start = 0
	}
	if !scene {
		c.scenes[0].vpnID = ""
	}
	rows := c.accountLines(false)
	sel := rows[start].selection
	d := loginDialog{lines: rows, selection: sel, server: sel.server}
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
	if ui.send(loginLine, 0x146, 0, 0) != len(d.lines) || ui.send(loginLine, 0x147, 0, 0) != start {
		t.Fatal("dropdown initialization")
	}
	if server, ok := formText(ui.ctrl(loginServer)); !ok || server != sel.server || d.pending != nil || d.child != nil {
		t.Fatal("incorrect preselection or automatic login")
	}
	if v, _, _ := user32.NewProc("IsWindowEnabled").Call(ui.ctrl(loginSceneCheck)); ui.ctrl(loginSceneCheck) == 0 || (v != 0) != scene {
		t.Fatal("scene check availability")
	}
	if scene {
		checkHiddenSceneQuery(t, &d, c, instance)
	}
	if v, _, _ := user32.NewProc("IsWindowEnabled").Call(ui.ctrl(loginSceneVPN)); ui.ctrl(loginSceneVPN) == 0 || (v != 0) != scene {
		t.Fatal("scene availability")
	}
	for _, i := range []int{1, len(rows) - 1, 0} {
		ui.label(loginUser, "lab")
		ui.label(loginPassword, "synthetic")
		ui.send(loginPassword, 0xcc, 0, 0)
		ui.send(loginReveal, 0xf1, 1, 0)
		ui.send(loginLine, 0x14e, uintptr(i), 0)
		loginProc(h, 0x111, loginLine|1<<16, ui.ctrl(loginLine))
		if v, _, _ := user32.NewProc("IsWindowEnabled").Call(ui.ctrl(loginSceneVPN)); (v != 0) != (scene && i == 0) {
			t.Fatal("scene enabled for wrong line")
		}
		if v, _, _ := user32.NewProc("IsWindowEnabled").Call(ui.ctrl(loginSceneCheck)); (v != 0) != (scene && i == 0) {
			t.Fatal("stale scene check")
		}
		if d.selection != d.lines[i].selection || d.pending != nil || d.child != nil {
			t.Fatal("wrong row or automatic login")
		}
		style, _, _ := user32.NewProc("GetWindowLongW").Call(ui.ctrl(loginServer), ^uintptr(15))
		if server, ok := formText(ui.ctrl(loginServer)); !ok || server != d.selection.server || (style&0x800 != 0) != (d.selection.server != "") {
			t.Fatal("wrong gateway or read-only state")
		}
		for _, id := range []uintptr{loginUser, loginPassword} {
			if v, ok := formText(ui.ctrl(id)); !ok || v != "" {
				t.Fatal("account survived gateway change")
			}
		}
		if ui.send(loginPassword, 0xd2, 0, 0) == 0 || ui.send(loginReveal, 0xf0, 0, 0) != 0 {
			t.Fatal("mask not restored")
		}
	}
	d.finished = true
	ui.send(loginLine, 0x14e, 1, 0)
	d.chooseLine()
	if d.selection != d.lines[0].selection || d.lineCurrent() {
		t.Fatal("changed completed selection or accepted unmatched row")
	}
}
