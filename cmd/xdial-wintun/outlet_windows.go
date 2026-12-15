package main

import (
	"fmt"
	"strings"
	"unsafe"
)

func outletFields(first formField, label string, rows []memberChoice, current string, initial bool) []formField {
	field := formField{Label: label, Selected: -1}
	for i, r := range rows {
		field.Choices = append(field.Choices, fmt.Sprintf("%d. %s", r.ordinal, r.label))
		if r.id == current {
			field.Selected = i
		}
	}
	if initial && field.Selected < 0 && len(rows) > 0 {
		field.Selected = 0
	}
	return []formField{first, {Label: "搜索线路（名称、协议、来源，用空格分隔）", FilterNext: true}, field}
}

func enableFormSave(hwnd uintptr, enabled bool) {
	button, _, _ := user32.NewProc("GetDlgItem").Call(hwnd, formSave)
	var on uintptr
	if enabled {
		on = 1
	}
	user32.NewProc("EnableWindow").Call(button, on)
}

func rememberFilteredChoice(hwnd uintptr, i int) bool {
	f := &formDraft[i]
	idx, _, _ := user32.NewProc("SendDlgItemMessageW").Call(hwnd, uintptr(formFirst+i), 0x147, 0, 0)
	if idx >= uintptr(len(f.visible)) {
		return false
	}
	f.Selected = f.visible[idx]
	return true
}

// Only user selection changes the original index. A filter may temporarily
// hide that choice, in which case clearing the filter restores it.
func refreshFilteredChoices(hwnd uintptr, i int) bool {
	if i+1 >= len(formDraft) {
		return false
	}
	ctrl, _, _ := user32.NewProc("GetDlgItem").Call(hwnd, uintptr(formFirst+i))
	if ctrl == 0 {
		return false
	}
	query, ok := formText(ctrl)
	if !ok {
		return false
	}
	f := &formDraft[i+1]
	id := uintptr(formFirst + i + 1)
	send := user32.NewProc("SendDlgItemMessageW")
	send.Call(hwnd, id, 0x14b, 0, 0) // CB_RESETCONTENT
	f.visible = f.visible[:0]
	selected := -1
	words := strings.Fields(strings.ToLower(query))
	for n, label := range f.Choices {
		if !matchesMember(label, words) {
			continue
		}
		p := wide(label)
		if p == nil {
			return false
		}
		idx, _, _ := send.Call(hwnd, id, 0x143, 0, uintptr(unsafe.Pointer(p)))
		if idx != uintptr(len(f.visible)) {
			return false
		}
		if n == f.Selected {
			selected = int(idx)
		}
		f.visible = append(f.visible, n)
	}
	if len(f.visible) == 0 {
		send.Call(hwnd, id, 0x143, 0, uintptr(unsafe.Pointer(wide("没有匹配的线路"))))
		send.Call(hwnd, id, 0x14e, 0, 0)
	} else {
		send.Call(hwnd, id, 0x14e, uintptr(selected), 0)
	}
	enableFormSave(hwnd, selected >= 0)
	return true
}
