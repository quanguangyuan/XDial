package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var sceneCheckCallback = windows.NewCallback(sceneCheckProc)

type sceneCheckDialog struct {
	hwnd uintptr
	sceneComparison
	settings      bool
	initialTarget string
	ranges        *sceneRanges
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
	if d.settingsEntry != nil {
		pair, err := d.checkedSettingsScene(currentLibrary)
		if err != nil {
			ui.label(loginStatus, err.Error())
			return
		}
		d.check = &sceneCheckDialog{sceneComparison: pair}
	} else {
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
		d.beginCheck(plan)
	}
	defer func() { d.check = nil }()
	if !d.check.show(d.hwnd) && !d.closing {
		ui.label(loginStatus, "无法打开场景网段检查窗口。")
	}
}

func (s *settingsDialog) openSceneCheck(row memberChoice) {
	lib, err := currentLibrary()
	if err != nil {
		showError(errLibrary)
		return
	}
	pair, err := tray.catalog.settingsSceneCheck(lib, row)
	if err != nil {
		showError(err)
		return
	}
	if !s.current() {
		return
	}
	s.check = &sceneCheckDialog{sceneComparison: pair, settings: true, initialTarget: s.sceneTarget}
	defer func() { s.check = nil }()
	if !s.check.show(s.hwnd) && !tray.quitting {
		message("XDial 设置", "无法打开场景网段检查窗口。", 0x30)
	}
}

func (check *sceneCheckDialog) show(owner uintptr) bool {
	template := check.template()
	var instance windows.Handle
	if len(template) == 0 || windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance) != nil {
		return false
	}
	result, _, _ := user32.NewProc("DialogBoxIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&template[0])), owner, sceneCheckCallback, 0)
	return result != ^uintptr(0)
}

// Mask any draft without reading it. The child has no path to submit
// credentials or request authorization, including on Enter or Escape.
func (d *loginDialog) beginCheck(plan *sceneProgram) {
	ui := settingsDialog{hwnd: d.hwnd}
	if password := ui.ctrl(loginPassword); password != 0 {
		ui.send(loginReveal, 0xf1, 0, 0)
		ui.send(loginPassword, 0xcc, 0x25cf, 0)
		user32.NewProc("InvalidateRect").Call(password, 0, 1)
	}
	line, _ := tray.catalog.cardLine(d.selection.line)
	d.check = &sceneCheckDialog{sceneComparison: sceneComparison{selected: scenePreview{
		scene: tray.catalog.sceneCard(d.selection.scene).scene, line: line, program: plan,
	}}}
}

func (check *sceneCheckDialog) template() []uint16 {
	const tab = 0x10000
	var extra uint16
	back, title := "返回账号窗口", check.selected.scene
	if check.settings {
		back, title = "返回设置", "当前场景 · "+title
	}
	if check.current.scene != "" {
		extra = 68
		title = "所选场景（未切换） · " + check.selected.scene
	}
	width := uint16(300)
	if check.changes != nil {
		width = 470
	}
	height := uint16(245) + extra
	if check.settings {
		height += 60
	}
	b := newDialogTemplate("XDial · 检查场景网段", width, height)
	b.item(0x82, 0xffff, 0x4080, 14, 10, 272, 14, title)
	b.item(0x82, 0xffff, 0x4080, 14, 27, 272, 14, check.selected.line)
	b.item(0x82, 0xffff, 0x80, 14, 51, 69, 14, "IPv4 或网段")
	b.item(0x81, loginTarget, tab|0x800080, 83, 47, 203, 19, "")
	b.item(0x82, loginTargetResult, 0x80, 14, 72, 272, 30, "")
	if extra > 0 {
		b.item(0x82, 0xffff, 0x4080, 14, 105, 272, 14, "当前场景 · "+check.current.scene)
		if check.current.program == nil {
			b.item(0x82, 0xffff, 0x80, 14, 122, 272, 44, "暂不能对比。"+check.comparisonIssue)
		} else {
			b.item(0x82, 0xffff, 0x4080, 14, 122, 272, 14, check.current.line)
			b.item(0x82, prefsCurrentResult, 0x80, 14, 139, 272, 30, "")
		}
	}
	b.item(0x82, prefsVPNTitle, 0x80, 14, 105+extra, 133, 14, "")
	b.item(0x81, loginPrefixes, tab|0x00a00844, 14, 120+extra, 133, 58, "")
	b.item(0x82, prefsDirectTitle, 0x80, 153, 105+extra, 133, 14, "")
	b.item(0x81, prefsDirectRanges, tab|0x00a00844, 153, 120+extra, 133, 58, "")
	b.item(0x82, 0xffff, 0x80, 14, 184+extra, 272, 29, "以上两列仅显示所选场景的私网分流。实际范围还受网关和本机路由限制。")
	if check.changes != nil {
		b.item(0x82, 0xffff, 0x11, 297, 10, 1, 257, "")
		b.item(0x82, 0xffff, 0x80, 309, 10, 147, 14, "VPN 候选变化 · 相对当前场景")
		b.item(0x82, prefsChangeScope, 0x80, 309, 27, 147, 26, "")
		b.item(0x82, prefsAddedTitle, 0x80, 309, 56, 147, 14, "")
		b.item(0x81, prefsAddedRanges, tab|0x00a00844, 309, 72, 147, 46, "")
		b.item(0x82, prefsRemovedTitle, 0x80, 309, 122, 147, 14, "")
		b.item(0x81, prefsRemovedRanges, tab|0x00a00844, 309, 138, 147, 46, "")
		b.item(0x82, prefsSwitchedTitle, 0x80, 309, 188, 147, 14, "")
		b.item(0x82, prefsSwitchDirection, 0x80, 309, 203, 147, 14, "")
		b.item(0x81, prefsSwitchedRanges, tab|0x00a00844, 309, 220, 147, 46, "")
	}
	if check.settings {
		b.item(0x81, prefsBindingReport, tab|0x00a00844, 14, 215+extra, width-28, 55, "")
		b.item(0x80, prefsInspectMapping, tab|0x08000000, 14, height-30, 105, 20, "查看命中映射")
	}
	b.item(0x80, formCancel, tab, width-90, height-30, 76, 20, back)
	return b.template()
}

func (check *sceneCheckDialog) explain(ui *settingsDialog, input string) {
	if check.settings {
		label := "查看命中映射"
		if mappingSummaryQuery(input) {
			label = "按映射统计"
		}
		ui.label(prefsInspectMapping, label)
		ui.enable(prefsInspectMapping, check.canInspectMappings(input))
		ui.label(prefsBindingReport, "")
	}
	ui.label(loginTargetResult, check.selected.program.explain(input))
	view := check.ranges.view(input)
	ui.label(prefsVPNTitle, view.vpnTitle)
	ui.label(loginPrefixes, view.vpn)
	ui.label(prefsDirectTitle, view.directTitle)
	ui.label(prefsDirectRanges, view.direct)
	if check.current.program != nil {
		ui.label(prefsCurrentResult, check.current.program.explain(input))
	}
	if check.changes != nil {
		view := check.changes.view(input)
		ui.label(prefsChangeScope, view.scope)
		ui.label(prefsAddedTitle, view.addedTitle)
		ui.label(prefsAddedRanges, view.added)
		ui.label(prefsRemovedTitle, view.removedTitle)
		ui.label(prefsRemovedRanges, view.removed)
		ui.label(prefsSwitchedTitle, view.switchedTitle)
		ui.label(prefsSwitchDirection, view.direction)
		ui.label(prefsSwitchedRanges, view.switched)
	}
}

func (check *sceneCheckDialog) inspectMapping(ui *settingsDialog) {
	if !check.settings || check.ranges == nil {
		return
	}
	input, ok := formText(ui.ctrl(loginTarget))
	if !ok || !check.canInspectMappings(input) {
		return
	}
	s := settingsWindow
	if s == nil || s.check != check || !s.current() {
		ui.label(prefsBindingReport, errChanged.Error())
		return
	}
	lib, err := currentLibrary()
	if err != nil {
		ui.label(prefsBindingReport, errLibrary.Error())
		return
	}
	report, err := check.mappingReport(tray.catalog, lib, input)
	if err != nil {
		report = err.Error()
	}
	ui.label(prefsBindingReport, report)
}

func sceneCheckProc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	var check *sceneCheckDialog
	if loginWindow != nil {
		check = loginWindow.check
	}
	if check == nil && settingsWindow != nil {
		check = settingsWindow.check
	}
	if check == nil {
		return 0
	}
	ui := settingsDialog{hwnd: hwnd}
	if msg == 0x110 {
		check.hwnd = hwnd
		ranges, err := check.selected.program.ranges()
		if err != nil {
			ui.label(loginTargetResult, err.Error())
			ui.enable(loginTarget, false)
			return 1
		}
		check.ranges = ranges
		ui.send(loginTarget, 0xc5, 512, 0)
		if check.initialTarget != "" {
			ui.label(loginTarget, check.initialTarget)
		}
		check.explain(&ui, check.initialTarget)
		return 1
	}
	if check.hwnd != hwnd {
		return 0
	}
	switch msg {
	case 0x111:
		switch w & 0xffff {
		case loginTarget:
			if w>>16 == 0x300 && check.ranges != nil {
				input, ok := formText(ui.ctrl(loginTarget))
				if !ok {
					input = ""
				}
				check.explain(&ui, input)
			}
		case prefsInspectMapping:
			if w>>16 == 0 {
				check.inspectMapping(&ui)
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
