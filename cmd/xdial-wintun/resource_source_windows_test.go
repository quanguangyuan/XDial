package main

import "testing"

func TestCatalogResourceFormWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := catalog{editorID: "remote", remoteEditor: true, sources: []sourceRow{{ID: "remote", Remote: true}, {ID: "local", Name: "Same"}, {ID: "new", Name: "Same"}}}
	for _, mode := range []string{"save", "sample", "cancel", "stale", "dir", "phase", "invalid"} {
		tray.catalog = c
		tray.options.dir = "synthetic"
		tray.quitting = false
		tray.previewLocked = mode == "sample"
		if mode == "sample" {
			tray.options.dir = ""
		}
		tray.phase = trayIdle
		calls, saves := 0, 0
		resourceForm(catalogEdit{op: "manualRule"}, "Test", "", manualFields(catalogEdit{}, 0), func(e *catalogEdit, f []formField) bool { e.name = f[0].Value; return true }, func(_ uintptr, _, _ string, fields []formField) bool {
			calls++
			if calls > 1 || len(fields) != 6 || fields[5].Choices[1] != "第 3 项 · Same" || len(formTemplate("Test", "", fields)) == 0 {
				t.Fatal(fields)
			}
			fields[0].Value = "Edited"
			fields[5].Selected = 1
			switch mode {
			case "stale":
				tray.catalog.revision[0]++
			case "dir":
				tray.options.dir = "other"
			case "phase":
				tray.phase = trayOnline
			case "invalid":
				fields[5].Selected = 2
			}
			return mode != "cancel"
		}, func(e catalogEdit) error {
			saves++
			if e.name != "Edited" || e.index != 2 || e.targetSourceID != "new" {
				t.Fatal(e)
			}
			return nil
		}, func(e error) { t.Fatal(e) })
		if calls != 1 || (saves == 1) != (mode == "save" || mode == "sample") {
			t.Fatal(mode, calls, saves)
		}
	}
}

func TestCatalogSingleDestinationWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	tray.catalog = catalog{sources: []sourceRow{{ID: "sub", Remote: true}, {ID: "local"}}}
	tray.options = trayOptions{}
	tray.phase = trayIdle
	tray.quitting = false
	tray.previewLocked = false
	saved := false
	showVPNForm(lineRow{}, 0, func(_ uintptr, title, hint string, fields []formField) bool {
		if len(fields) != 3 || !fields[2].Toggle || hint != "" || fields[1].Cue == "" || formTemplate(title, hint, fields) == nil {
			t.Fatal("unexpected create form")
		}
		fields[0].Value = "Test"
		fields[1].Value = "example.invalid"
		fields[2].Selected = 1
		return true
	}, func(e catalogEdit) error {
		saved = true
		if e.enabled || e.targetSourceID != "local" || e.index != 1 {
			t.Fatal("wrong destination or state")
		}
		return nil
	})
	if !saved {
		t.Fatal("missing save")
	}
}
