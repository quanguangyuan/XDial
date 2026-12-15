package main

import "errors"

// Only the name is editable here. The save operation resolves the source
// from the same library revision and never needs matching text in the form.
func showCopyForm(c catalog, change catalogEdit, title, hint string, duplicate error, form func(uintptr, string, string, []formField, string) bool, save func(catalogEdit) error, report func(error)) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && c.revision == tray.catalog.revision && sample == previewOnly()
	}
	fields := []formField{{Label: "副本名称", Value: change.name}}
	for current() && form(tray.hwnd, title, hint, fields, "复制") {
		if !current() {
			if !tray.quitting {
				report(errChanged)
			}
			return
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
