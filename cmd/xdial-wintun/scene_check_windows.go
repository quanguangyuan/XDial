package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var sceneCheckCallback = windows.NewCallback(sceneCheckProc)

type sceneCheckDialog struct {
	hwnd    uintptr
	program *sceneProgram
}

func (d *loginDialog) enableSceneButtons() {
	ui := settingsDialog{hwnd: d.hwnd}
	enabled := d.selection.server != "" && !d.selection.temporary
	ui.enable(loginSceneVPN, enabled)
	ui.enable(loginSceneCheck, enabled)
}

func (d *loginDialog) openSceneCheck() {
	if d.check != nil || d.finished || d.system != nil || d.stopped != nil || d.pending != nil || d.child != nil || d.web != nil || d.closing || tray.quitting || tray.previewLocked || !tray.canStart() || previewOnly() || d.selection.temporary || d.selection.server == "" {
		return
	}
	ui := settingsDialog{hwnd: d.hwnd}
	if !d.lineCurrent() {
		ui.label(loginStatus, errChanged.Error())
		return
	}
	lib, err := currentLibrary()
	if err != nil {
		ui.label(loginStatus, errLibrary.Error())
		return
	}
	plan, err := d.selection.sceneProgram(tray.catalog, lib)
	if err != nil {
		ui.label(loginStatus, err.Error())
		return
	}
	template := sceneCheckTemplate(tray.catalog, d.selection, len(plan.prefixes))
	var instance windows.Handle
	if len(template) == 0 || windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance) != nil {
		ui.label(loginStatus, "无法打开场景网段检查窗口。")
		return
	}
	d.beginCheck(plan)
	defer func() { d.check = nil }()
	result, _, _ := user32.NewProc("DialogBoxIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&template[0])), d.hwnd, sceneCheckCallback, 0)
	if result == ^uintptr(0) && !d.closing {
		ui.label(loginStatus, "无法打开场景网段检查窗口。")
	}
}

// Mask any draft without reading it. The child has no path to submit
// credentials or request authorization, including on Enter or Escape.
func (d *loginDialog) beginCheck(plan *sceneProgram) {
	ui := settingsDialog{hwnd: d.hwnd}
	ui.send(loginReveal, 0xf1, 0, 0)
	ui.send(loginPassword, 0xcc, 0x25cf, 0)
	user32.NewProc("InvalidateRect").Call(ui.ctrl(loginPassword), 0, 1)
	d.check = &sceneCheckDialog{program: plan}
}

func sceneCheckTemplate(c catalog, sel systemSelection, count int) []uint16 {
	const tab = 0x10000
	b := newDialogTemplate("XDial · 检查场景网段", 300, 245)
	label, _ := c.cardLine(sel.line)
	b.item(0x82, 0xffff, 0x4080, 14, 10, 272, 14, c.sceneCard(sel.scene).scene)
	b.item(0x82, 0xffff, 0x4080, 14, 27, 272, 14, label)
	b.item(0x82, 0xffff, 0x80, 14, 51, 69, 14, "目标 IPv4")
	b.item(0x81, loginTarget, tab|0x800080, 83, 47, 203, 19, "")
	b.item(0x82, loginTargetResult, 0x80, 14, 72, 272, 30, "")
	b.item(0x82, 0xffff, 0x80, 14, 105, 272, 14, fmt.Sprintf("场景候选网段（%d）", count))
	b.item(0x81, loginPrefixes, tab|0x00a00844, 14, 120, 272, 58, "")
	b.item(0x82, 0xffff, 0x80, 14, 184, 272, 29, "仅检查打开时的配置，未连接或探测。实际范围还受网关和本机路由限制。")
	b.item(0x80, formCancel, tab, 210, 215, 76, 20, "返回账号窗口")
	return b.template()
}

func sceneCheckProc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	if loginWindow == nil || loginWindow.check == nil {
		return 0
	}
	check := loginWindow.check
	ui := settingsDialog{hwnd: hwnd}
	if msg == 0x110 {
		check.hwnd = hwnd
		list := prefixList(check.program.prefixes)
		if list == "" {
			list = errSceneEmpty.Error()
		}
		ui.label(loginPrefixes, list)
		ui.send(loginTarget, 0xc5, 64, 0)
		ui.label(loginTargetResult, check.program.explain(""))
		return 1
	}
	if check.hwnd != hwnd {
		return 0
	}
	switch msg {
	case 0x111:
		switch w & 0xffff {
		case loginTarget:
			if w>>16 == 0x300 {
				input, ok := formText(ui.ctrl(loginTarget))
				if !ok {
					input = ""
				}
				ui.label(loginTargetResult, check.program.explain(input))
			}
		case formCancel:
			user32.NewProc("EndDialog").Call(hwnd, formCancel)
		}
		return 1
	case 0x10:
		user32.NewProc("EndDialog").Call(hwnd, formCancel)
		return 1
	case 0x82: // WM_NCDESTROY
		check.hwnd = 0
	}
	return 0
}
