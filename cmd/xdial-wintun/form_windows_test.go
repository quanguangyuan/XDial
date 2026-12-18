package main

import (
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestFormBounds(t *testing.T) {
	for _, n := range []int{0, maxFormFields + 1} {
		if editForm(0, "编辑", "", make([]formField, n)) {
			t.Fatalf("accepted %d fields", n)
		}
	}
	for n := 1; n <= maxFormFields; n++ {
		fields := make([]formField, n)
		plain := formTemplate("编辑", "", fields)
		withHint := formTemplate("编辑", "说明", fields)
		if int(plain[4]) != 2*n+2 || withHint[4] != plain[4]+1 || withHint[8] <= plain[8] {
			t.Fatalf("invalid layout for %d fields", n)
		}
	}
	if formTemplate("编辑", "", []formField{{Label: "错\x00误"}}) != nil {
		t.Fatal("embedded NUL in template")
	}
}

// Drive the real controls during WM_INITDIALOG, before the dialog is shown.
var onFormInit func(uintptr)

func testFormProc(hwnd uintptr, message uint32, w, l uintptr) uintptr {
	handled := formProc(hwnd, message, w, l)
	if message == 0x110 {
		onFormInit(hwnd)
	}
	return handled
}

func TestFormModal(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	owner, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x80000000, 0, 0, 1, 1, 0, 0, 0, 0)
	if owner == 0 {
		t.Fatal(err)
	}
	defer user32.NewProc("DestroyWindow").Call(owner)
	original := formCallback
	defer func() { formCallback, onFormInit = original, nil }()
	formCallback = windows.NewCallback(testFormProc)
	initial := []formField{
		{Label: "名称", Value: "中文", Selected: 7},
		{Label: "类型", Choices: []string{"乙", "甲"}, Selected: 1, Value: "保留"},
		{Label: "来源", Value: "本地", ReadOnly: true},
		{Label: "状态", Choices: []string{"开", "关"}, ReadOnly: true},
	}
	value := strings.Repeat("测试🌐", 512)
	for _, action := range []uintptr{formSave, formCancel, 0x10} {
		fields := slices.Clone(initial)
		opened := false
		onFormInit = func(hwnd uintptr) {
			opened = true
			if enabled, _, _ := user32.NewProc("IsWindowEnabled").Call(owner); enabled != 0 {
				t.Error("owner still enabled")
			}
			var buf [16]uint16
			user32.NewProc("GetDlgItemTextW").Call(hwnd, formFirst, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			if windows.UTF16ToString(buf[:]) != initial[0].Value {
				t.Error("initial text missing")
			}
			for i, mask := range []uintptr{0x80, 3, 0x800, 0x08000003} {
				ctrl, _, _ := user32.NewProc("GetDlgItem").Call(hwnd, uintptr(formFirst+i))
				style, _, _ := user32.NewProc("GetWindowLongW").Call(ctrl, ^uintptr(15)) // GWL_STYLE
				if style&mask != mask {
					t.Errorf("field %d has style %#x", i, style)
				}
			}
			send := user32.NewProc("SendDlgItemMessageW")
			if idx, _, _ := send.Call(hwnd, formFirst+1, 0x147, 0, 0); idx != 1 {
				t.Error("initial selection missing")
			}
			// Programmatic changes can reach even disabled or read-only controls.
			for _, i := range []uintptr{0, 2} {
				user32.NewProc("SetDlgItemTextW").Call(hwnd, formFirst+i, uintptr(unsafe.Pointer(wide(value))))
				send.Call(hwnd, formFirst+i+1, 0x14e, i/2, 0)
			}
			// Send the same commands as Enter/Esc without needing an active desktop.
			message, command := uint32(0x111), action // WM_COMMAND
			if action == 0x10 {
				message, command = 0x10, 0 // WM_CLOSE
			}
			if formProc(hwnd, message, command, 0) == 0 {
				t.Error("unhandled dialog action")
				user32.NewProc("EndDialog").Call(hwnd, formCancel)
			}
		}
		saved := editForm(owner, "编辑", "说明 & 提示", fields)
		want := slices.Clone(initial)
		if action == formSave {
			want[0].Value, want[1].Selected = value, 0
		}
		if !opened || saved != (action == formSave) || !reflect.DeepEqual(fields, want) {
			t.Errorf("action %d: opened=%t, saved=%t, unexpected result", action, opened, saved)
		}
		if enabled, _, _ := user32.NewProc("IsWindowEnabled").Call(owner); enabled == 0 || formDraft != nil {
			t.Fatal("modal state not restored")
		}
	}

	// Exercise the production F8 field list. A previous four-field cap
	// silently discarded this dialog before it ever reached WM_INITDIALOG.
	for _, action := range []uintptr{formSave, formCancel} {
		fields := manualFields(catalogEdit{name: "Lab", networks: "192.0.2.0/24", enabled: true, invert: true}, 1)
		if len(fields) != 5 {
			t.Fatal("missing match mode")
		}
		opened := false
		onFormInit = func(hwnd uintptr) {
			opened = true
			send := user32.NewProc("SendDlgItemMessageW")
			if selected, _, _ := send.Call(hwnd, formFirst+4, 0x147, 0, 0); selected != 1 {
				t.Error("exclusion not restored")
			}
			send.Call(hwnd, formFirst+4, 0x14e, 0, 0)
			formProc(hwnd, 0x111, action, 0)
		}
		saved := editForm(owner, "编辑手动规则", "", fields)
		if !opened || saved != (action == formSave) || fields[4].Selected != int(action-formSave) || fields[3].Selected != 0 {
			t.Fatal("manual rule form round trip")
		}
	}
	for _, action := range []uintptr{formSave, formCancel} {
		fields := groupTimingFields(groupRow{interval: "4m", customURL: true, followed: true})
		if len(fields) != 3 || fields[2].Value != "" || fields[1].Selected != keepTestURL {
			t.Fatal("unexpected timing fields")
		}
		opened := false
		onFormInit = func(hwnd uintptr) {
			opened = true
			user32.NewProc("SetDlgItemTextW").Call(hwnd, formFirst, uintptr(unsafe.Pointer(wide("90s"))))
			user32.NewProc("SendDlgItemMessageW").Call(hwnd, formFirst+1, 0x14e, resetTestURL, 0)
			formProc(hwnd, 0x111, action, 0)
		}
		saved := editForm(owner, "测速参数", "", fields)
		if !opened || saved != (action == formSave) {
			t.Fatal("timing form")
		}
		if saved && (fields[0].Value != "90s" || fields[1].Selected != resetTestURL) || !saved && (fields[0].Value != "4m" || fields[1].Selected != keepTestURL) {
			t.Fatal("timing save or cancellation")
		}
	}
	// Exercise both forms with duplicate names from distinct sources. Filter
	// changes must not select the first remaining row implicitly.
	rows := []memberChoice{{"e", "Same · VPN · East", 2}, {"w", "Same · VPN · West", 4}}
	for _, action := range []uintptr{formSave, formCancel} {
		fields := outletFields(formField{Label: "规则", Value: "Rule", ReadOnly: true}, "出口", rows, "e", false)
		onFormInit = func(hwnd uintptr) {
			send := user32.NewProc("SendDlgItemMessageW")
			button, _, _ := user32.NewProc("GetDlgItem").Call(hwnd, formSave)
			check := func(query string, count int, enabled bool) {
				user32.NewProc("SetDlgItemTextW").Call(hwnd, formFirst+1, uintptr(unsafe.Pointer(wide(query))))
				on, _, _ := user32.NewProc("IsWindowEnabled").Call(button)
				if (on != 0) != enabled || len(formDraft[2].visible) != count {
					t.Error("filter state", query, formDraft[2].visible, on)
				}
			}
			check("no-match", 0, false)
			if rememberFilteredChoice(hwnd, 2) {
				t.Error("placeholder selected")
			}
			check("#2", 1, true)
			check("#3", 0, false)
			check("WEST vpn", 1, false)
			check("#4 west", 1, false)
			send.Call(hwnd, formFirst+2, 0x14e, 0, 0)
			formProc(hwnd, 0x111, (1<<16)|(formFirst+2), 0)
			check("east", 1, false)
			check("", 2, true)
			idx, _, _ := send.Call(hwnd, formFirst+2, 0x147, 0, 0)
			if idx != 1 {
				t.Error("selection not restored", idx)
			}
			check("West", 1, true)
			formProc(hwnd, 0x111, action, 0)
		}
		saved := editForm(owner, "场景规则映射", "", fields)
		if saved != (action == formSave) || saved && fields[2].Selected != 1 || !saved && fields[2].Selected != 0 {
			t.Fatal("filtered selection changed identity", fields)
		}
	}
	if outletFields(formField{}, "默认线路", rows, "", true)[2].Selected != 0 || outletFields(formField{}, "出口", rows, "", false)[2].Selected != -1 {
		t.Fatal("wrong default for new scene or binding")
	}
	// F3 has two independent filters. A valid selection in one control
	// cannot re-enable review while the other control hides its selection.
	for _, action := range []uintptr{formSave, formCancel} {
		fields := []formField{{Label: "名称", Value: "Group"}, {Label: "出口", FilterNext: true}, {Choices: []string{"Same East", "Same West"}}, {Label: "场景", FilterNext: true}, {Choices: []string{"仅建组", "Scene East", "Scene West"}}}
		onFormInit = func(hwnd uintptr) {
			button, _, _ := user32.NewProc("GetDlgItem").Call(hwnd, formSave)
			check := func(want bool) {
				on, _, _ := user32.NewProc("IsWindowEnabled").Call(button)
				if (on != 0) != want {
					t.Error("review enabled", on, want)
				}
			}
			filter := func(n uintptr, q string) {
				user32.NewProc("SetDlgItemTextW").Call(hwnd, formFirst+n, uintptr(unsafe.Pointer(wide(q))))
			}
			choose := func(n uintptr) {
				user32.NewProc("SendDlgItemMessageW").Call(hwnd, formFirst+n, 0x14e, 0, 0)
				formProc(hwnd, 0x111, (1<<16)|(formFirst+n), 0)
			}
			check(true)
			filter(3, "west")
			check(false)
			filter(1, "west")
			choose(2)
			check(false)
			filter(1, "absent")
			choose(4)
			check(false)
			filter(1, "")
			check(true)
			filter(3, "east")
			check(false)
			filter(1, "west")
			check(false)
			filter(3, "")
			check(true)
			formProc(hwnd, 0x111, action, 0)
		}
		saved := actionForm(owner, "新建组", "", fields, "核对")
		if saved != (action == formSave) || saved && (fields[2].Selected != 1 || fields[4].Selected != 2) || !saved && (fields[2].Selected != 0 || fields[4].Selected != 0) {
			t.Fatal("wrong original indexes")
		}
	}
	multi := []formField{{Label: "域名", Value: "one.invalid", Multiline: true}}
	onFormInit = func(hwnd uintptr) {
		ctrl, _, _ := user32.NewProc("GetDlgItem").Call(hwnd, formFirst)
		style, _, _ := user32.NewProc("GetWindowLongW").Call(ctrl, ^uintptr(15))
		if style&0x1044 != 0x1044 {
			t.Error("multiline style")
		}
		user32.NewProc("SetDlgItemTextW").Call(hwnd, formFirst, uintptr(unsafe.Pointer(wide("one.invalid\r\ntwo.invalid"))))
		formProc(hwnd, 0x111, formSave, 0)
	}
	if !editForm(owner, "规则", "", multi) || multi[0].Value != "one.invalid\r\ntwo.invalid" {
		t.Fatal("multiline round trip")
	}
}
