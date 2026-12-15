package main

import "errors"

// The save operation resolves the source
// from the same library revision and never needs matching text in the form.
func showCopyForm(c catalog, change catalogEdit, title, hint string, duplicate error, form func(uintptr, string, string, []formField, string) bool, save func(catalogEdit) error, report func(error)) {
	phase, dir := tray.phase, tray.options.dir
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && c.revision == tray.catalog.revision && dir == tray.options.dir
	}
	fields := []formField{{Label: "副本名称", Value: change.name}}
	var targets []memberChoice
	if change.op == "copyRule" {
		field, rows := c.localSourceField()
		field.Label = "副本保存位置（不切换编辑来源）"
		field.Selected = -1
		for i, row := range rows {
			if row.id == c.ruleSources[change.id] {
				field.Selected = i
				break
			}
		}
		if field.Selected < 0 {
			return
		}
		targets = rows
		fields = append(fields, field)
	}
	for current() && form(tray.hwnd, title, hint, fields, "复制") {
		if !current() {
			if !tray.quitting {
				report(errChanged)
			}
			return
		}
		if len(targets) > 0 {
			i := fields[1].Selected
			if i < 0 || i >= len(targets) {
				return
			}
			change.index = targets[i].ordinal - 1
			change.targetSourceID = targets[i].id
		}
		change.name = fields[0].Value
		err := save(change)
		if err == nil {
			return
		}
		report(err)
		if errors.Is(err, errChanged) {
			reloadCatalog()
			return
		}
		if !errors.Is(err, duplicate) {
			return
		}
	}
}
