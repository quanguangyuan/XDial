package main

import "errors"

// Keep the chosen destination in the draft until the whole edit succeeds.
func resourceForm(e catalogEdit, title, hint string, fields []formField, read func(*catalogEdit, []formField) bool, form func(uintptr, string, string, []formField) bool, save func(catalogEdit) error, report func(error)) {
	c, dir, phase := tray.catalog, tray.options.dir, tray.phase
	current := func() bool {
		return !tray.quitting && (!tray.previewLocked || dir == "") && tray.canStart() && tray.phase == phase && tray.options.dir == dir && tray.catalog.revision == c.revision
	}
	var choices []memberChoice
	if e.id == "" {
		field, rows := c.localSourceField()
		if len(rows) == 0 {
			report(errors.New("请先在配置来源中新建空白本地来源"))
			return
		}
		if len(rows) == 1 {
			e.targetSourceID, e.index = rows[0].id, rows[0].ordinal-1
		} else {
			choices = rows
			fields = append(fields, field)
		}
	}
	for current() && form(tray.hwnd, title, hint, fields) {
		if !current() || !read(&e, fields) {
			return
		}
		if len(choices) > 0 {
			i := fields[len(fields)-1].Selected
			if i < 0 || i >= len(choices) {
				return
			}
			e.targetSourceID = choices[i].id
			e.index = choices[i].ordinal - 1
		}
		err := save(e)
		if err == nil {
			return
		}
		report(err)
		if errors.Is(err, errChanged) {
			reloadCatalog()
			return
		}
		if errors.Is(err, errLocked) {
			return
		}
	}
}
