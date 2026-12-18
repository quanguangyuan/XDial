package main

import "unsafe"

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
	return f.selectVisible(int(idx))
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
	selected := f.filterChoices(query)
	for j, n := range f.visible {
		p := wide(f.Choices[n])
		if p == nil {
			return false
		}
		idx, _, _ := send.Call(hwnd, id, 0x143, 0, uintptr(unsafe.Pointer(p)))
		if idx != uintptr(j) {
			return false
		}
	}
	if len(f.visible) == 0 {
		send.Call(hwnd, id, 0x143, 0, uintptr(unsafe.Pointer(wide("没有匹配的选项"))))
		send.Call(hwnd, id, 0x14e, 0, 0)
	} else {
		send.Call(hwnd, id, 0x14e, uintptr(selected), 0)
	}
	enableFormSave(hwnd, filteredChoicesReady(formDraft))
	return true
}
