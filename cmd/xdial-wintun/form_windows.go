package main

import (
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	formSave      = 1 // IDOK
	formCancel    = 2 // IDCANCEL
	formFirst     = 100
	maxFormFields = 6
)

// The tray thread runs one modal dialog at a time. Reuse a single callback
// without passing Go pointers through LPARAM or retaining a closure per call.
var (
	formCallback = windows.NewCallback(formProc)
	formDraft    []formField
)

func editForm(owner uintptr, title, hint string, fields []formField) bool {
	return actionForm(owner, title, hint, fields, "保存")
}
func actionForm(owner uintptr, title, hint string, fields []formField, action string) bool {
	if owner == tray.hwnd {
		owner = dialogOwner()
	}
	if len(fields) < 1 || len(fields) > maxFormFields || formDraft != nil {
		return false
	}
	template := actionTemplate(title, hint, fields, action)
	var instance windows.Handle
	if template == nil || windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance) != nil {
		return false
	}
	formDraft = slices.Clone(fields)
	defer func() { formDraft = nil }()
	result, _, _ := user32.NewProc("DialogBoxIndirectParamW").Call(
		uintptr(instance), uintptr(unsafe.Pointer(&template[0])), owner, formCallback, 0)
	if result != formSave {
		return false
	}
	for i := range formDraft {
		formDraft[i].visible = nil
	}
	copy(fields, formDraft)
	return true
}

// Standard DLGTEMPLATE, in dialog units. Each DLGITEMTEMPLATE starts on a
// DWORD boundary. The control count and final height are filled in last.
func formTemplate(title, hint string, fields []formField) []uint16 {
	return actionTemplate(title, hint, fields, "保存")
}
func actionTemplate(title, hint string, fields []formField, action string) []uint16 {
	const (
		width  = 258
		margin = 14
		inner  = width - 2*margin
		tab    = 0x00010000 // WS_TABSTOP
	)
	dialog := newDialogTemplate(title, width, 0)
	item := dialog.item
	y := uint16(margin)
	if hint != "" {
		item(0x82, 0xffff, 0x80, margin, y, inner, 20, hint) // STATIC | SS_NOPREFIX
		y += 24
	}
	for i, f := range fields {
		id := uint16(formFirst + i)
		if f.Toggle {
			if len(f.Choices) != 2 || f.Selected < 0 || f.Selected > 1 || f.ReadOnly {
				return nil
			}
			item(0x82, 0xffff, 0x4080, margin, y+4, inner-46, 12, f.Label)
			item(0x80, id, tab|11, width-margin-42, y, 42, 19, f.Label+" · "+f.Choices[f.Selected])
			y += 27
			continue
		}
		item(0x82, 0xffff, 0x4080, margin, y, inner, 12, f.Label)
		y += 16
		if len(f.Choices) == 0 {
			style := uint32(0x80 | tab) // ES_AUTOHSCROLL, frame drawn by the parent
			if f.Secret {
				style |= 0x20
			}
			height := uint16(12)
			if f.Multiline {
				style = 0x00201044 | tab
				height = 42
			}
			if f.ReadOnly {
				style = style&^tab | 0x800
			}
			item(0x81, id, style, margin+7, y+1, inner-14, height, f.Value)
			y += height + 14
		} else {
			style := uint32(0x00200003 | tab)
			if f.ReadOnly {
				style |= 0x08000000
			}
			item(0x85, id, style, margin, y-2, inner, 90, "")
			y += 24
		}
	}
	item(0x80, formCancel, tab|11, width-margin-117, y, 55, 16, "取消")
	item(0x80, formSave, tab|11, width-margin-55, y, 55, 16, action)
	dialog.data[8] = y + 16 + margin
	return dialog.template()
}

func initFormChoices(hwnd uintptr) bool {
	send := user32.NewProc("SendDlgItemMessageW")
	for i, f := range formDraft {
		if len(f.Choices) > 0 && !f.Toggle {
			ctrl, _, _ := user32.NewProc("GetDlgItem").Call(hwnd, uintptr(formFirst+i))
			lineListControls.NewProc("SetWindowSubclass").Call(ctrl, formChoiceCallback, 1, 0)
		}
		if f.Toggle {
			continue
		}
		if f.Cue != "" {
			send.Call(hwnd, uintptr(formFirst+i), 0x1501, 1, uintptr(unsafe.Pointer(wide(f.Cue))))
		}
		if f.FilterNext {
			if i+1 >= len(formDraft) || len(formDraft[i+1].Choices) == 0 || !refreshFilteredChoices(hwnd, i) {
				return false
			}
			continue
		}
		if len(f.Choices) == 0 || i > 0 && formDraft[i-1].FilterNext {
			continue
		}
		id := uintptr(formFirst + i)
		for j, choice := range f.Choices {
			p := wide(choice)
			if p == nil {
				return false
			}
			idx, _, _ := send.Call(hwnd, id, 0x143, 0, uintptr(unsafe.Pointer(p))) // CB_ADDSTRING
			if idx != uintptr(j) {
				return false
			}
		}
		send.Call(hwnd, id, 0x14e, uintptr(f.Selected), 0) // CB_SETCURSEL
	}
	return true
}

func formText(ctrl uintptr) (string, bool) {
	n, _, _ := user32.NewProc("GetWindowTextLengthW").Call(ctrl)
	buf := make([]uint16, n+1)
	if got, _, _ := user32.NewProc("GetWindowTextW").Call(ctrl, uintptr(unsafe.Pointer(&buf[0])), n+1); got != n {
		return "", false
	}
	return windows.UTF16ToString(buf), true
}

func readForm(hwnd uintptr) bool {
	for i := range formDraft {
		f := &formDraft[i]
		if f.ReadOnly || f.Toggle {
			continue
		}
		ctrl, _, _ := user32.NewProc("GetDlgItem").Call(hwnd, uintptr(formFirst+i))
		if ctrl == 0 {
			return false
		}
		if i > 0 && formDraft[i-1].FilterNext {
			if !rememberFilteredChoice(hwnd, i) {
				return false
			}
			continue
		}
		if len(f.Choices) != 0 {
			idx, _, _ := user32.NewProc("SendMessageW").Call(ctrl, 0x147, 0, 0) // CB_GETCURSEL
			f.Selected = int(int32(idx))                                        // -1 when nothing is selected
			continue
		}
		value, ok := formText(ctrl)
		if !ok {
			return false
		}
		f.Value = value
	}
	return true
}

func formProc(hwnd uintptr, message uint32, w, l uintptr) uintptr {
	result := uintptr(formCancel)
	switch message {
	case 0x14:
		return paintFormBackground(hwnd, w)
	case 0x2b:
		return paintFormButton(l)
	case 0x138, 0x133, 0x136:
		gdi.NewProc("SetBkMode").Call(w, 1)
		id, _, _ := user32.NewProc("GetDlgCtrlID").Call(l)
		if id >= formFirst && id < formFirst+uintptr(len(formDraft)) {
			return editColors(w, settingsInk)
		}
		gdi.NewProc("SetTextColor").Call(w, settingsMuted)
		return settingsBrush(w, settingsCanvas)
	case 0x110: // WM_INITDIALOG
		if initFormChoices(hwnd) {
			return 1 // focus the first tab stop
		}
	case 0x111: // WM_COMMAND
		i := int(w&0xffff) - formFirst
		if i >= 0 && i < len(formDraft) {
			switch {
			case w>>16 == 0 && l != 0 && formDraft[i].Toggle:
				f := &formDraft[i]
				f.Selected = 1 - f.Selected
				user32.NewProc("SetDlgItemTextW").Call(hwnd, uintptr(formFirst+i), uintptr(unsafe.Pointer(wide(f.Label+" · "+f.Choices[f.Selected]))))
				user32.NewProc("InvalidateRect").Call(l, 0, 1)
			case w>>16 == 0x100 || w>>16 == 0x200:
				user32.NewProc("InvalidateRect").Call(hwnd, 0, 1)
			case w>>16 == 0x300 && formDraft[i].FilterNext: // EN_CHANGE
				if !refreshFilteredChoices(hwnd, i) {
					user32.NewProc("EndDialog").Call(hwnd, formCancel)
				}
			case w>>16 == 1 && i > 0 && formDraft[i-1].FilterNext: // CBN_SELCHANGE
				enableFormSave(hwnd, rememberFilteredChoice(hwnd, i) && filteredChoicesReady(formDraft))
			default:
				return 0
			}
			return 1
		}
		switch w & 0xffff {
		case formSave:
			if !filteredChoicesReady(formDraft) {
				return 1
			}
			if readForm(hwnd) {
				result = formSave
			}
		case formCancel:
		default:
			return 0
		}
	case 0x10: // WM_CLOSE
	default:
		return 0
	}
	user32.NewProc("EndDialog").Call(hwnd, result)
	return 1
}

// Dialog units scale with the system font. Each DLGITEMTEMPLATE starts on
// a DWORD boundary, with the count kept in the shared DLGTEMPLATE header.
type dialogTemplate struct {
	data    []uint16
	invalid bool
}

func newDialogTemplate(title string, width, height uint16) *dialogTemplate {
	d := &dialogTemplate{data: []uint16{0x08c0, 0x80c8, 0, 0, 0, 0, 0, width, height, 0, 0}}
	d.text(uiText(title))
	d.data = append(d.data, 9)
	d.text("Microsoft YaHei UI")
	return d
}
func (d *dialogTemplate) text(s string) {
	u, err := windows.UTF16FromString(s)
	if err != nil || u[0] == 0xffff {
		d.invalid = true
		return
	}
	d.data = append(d.data, u...)
}
func (d *dialogTemplate) item(class, id uint16, style uint32, x, y, w, h uint16, caption string) {
	if len(d.data)%2 != 0 {
		d.data = append(d.data, 0)
	}
	style |= 0x50000000
	d.data = append(d.data, uint16(style), uint16(style>>16), 0, 0, x, y, w, h, id, 0xffff, class)
	if class == 0x80 || class == 0x82 { // fixed button and static captions; edits keep their data
		caption = uiText(caption)
	}
	d.text(caption)
	d.data = append(d.data, 0)
	d.data[4]++
}
func (d *dialogTemplate) template() []uint16 {
	if d.invalid {
		return nil
	}
	return d.data
}
