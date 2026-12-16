package main

import (
	"golang.org/x/sys/windows"
	"strings"
	"testing"
	"unsafe"
)

// Both windows use hidden templates and synthetic controls. No profile is loaded.
func checkHiddenSceneQuery(t *testing.T, d *loginDialog, c catalog, instance windows.Handle) {
	t.Helper()
	plan, e := compileSceneProgram(scopedFixture())
	if e != nil {
		t.Fatal(e)
	}
	owner := settingsDialog{hwnd: d.hwnd}
	owner.label(loginPassword, "synthetic")
	owner.send(loginReveal, 0xf1, 1, 0)
	owner.send(loginPassword, 0xcc, 0, 0)
	for i := 0; i < 2; i++ {
		d.beginCheck(plan)
		tpl := sceneCheckTemplate(c, d.selection, len(plan.prefixes))
		h, _, err := user32.NewProc("CreateDialogIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&tpl[0])), owner.hwnd, sceneCheckCallback, 0)
		if h == 0 {
			t.Fatal(err)
		}
		ui := settingsDialog{hwnd: h}
		if d.check.hwnd != h || d.hwnd != owner.hwnd || ui.ctrl(loginPassword) != 0 || ui.ctrl(loginUser) != 0 || ui.ctrl(formSave) != 0 || ui.ctrl(loginSystem) != 0 {
			t.Fatal("login controls or wrong owner")
		}
		if owner.send(loginPassword, 0xd2, 0, 0) == 0 || owner.send(loginReveal, 0xf0, 0, 0) != 0 {
			t.Fatal("password revealed")
		}
		if v, ok := formText(ui.ctrl(loginTarget)); !ok || v != "" {
			t.Fatal("retained query")
		}
		if v, ok := formText(ui.ctrl(loginPrefixes)); !ok || v != prefixList(plan.prefixes) {
			t.Fatal("wrong candidates")
		}
		for input, part := range map[string]string{"10.1.2.3": "直连", "172.16.0.1": "VPN 候选", "invalid": "完整"} {
			ui.label(loginTarget, input)
			if v, ok := formText(ui.ctrl(loginTargetResult)); !ok || !strings.Contains(v, part) {
				t.Fatal("wrong lookup", v)
			}
		}
		sceneCheckProc(h, 0x111, formSave, 0)
		loginProc(owner.hwnd, 0x111, formSave, 0)
		if d.pending != nil || d.child != nil || d.web != nil || d.finished {
			t.Fatal("unexpected login")
		}
		user32.NewProc("DestroyWindow").Call(h)
		if d.check.hwnd != 0 || d.hwnd != owner.hwnd {
			t.Fatal("child leaked")
		}
		d.check = nil
	}
	owner.label(loginPassword, "")
}
