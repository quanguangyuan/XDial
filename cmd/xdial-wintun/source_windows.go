package main

import (
	"fmt"
	"strings"
)

func sourceMenu() {
	if tray.menu || tray.previewLocked || previewOnly() || !tray.canStart() {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	chooseSource(tray.catalog, pick, func(query string) string {
		return numberedSearch(query, "搜索配置来源", "名称、本地或订阅")
	}, func(body string) bool { return message("切换编辑来源", body, 0x134) }, changeOnce)
}

func chooseSource(c catalog, menu func([]menuItem) int, search func(string) string, confirm func(string) bool, save func(catalogEdit)) {
	phase, dir := tray.phase, tray.options.dir
	current := func() bool {
		return !tray.quitting && !tray.previewLocked && dir != "" && tray.options.dir == dir && tray.canStart() && phase == tray.phase && c.revision == tray.catalog.revision
	}
	all := c.sourceChoices()
	query := ""
	inspect := false
	for current() {
		rows := filterNumberedRows(all, query, nil, false)
		items := []menuItem{{title: "勾选表示当前编辑来源 · 不切换场景", disabled: true}, {title: "搜索来源…"}, {title: "清除搜索", disabled: query == ""}}
		items = append(items, menuItem{title: "查看线路和规则（不切换来源）", checked: inspect})
		start := len(items)
		for _, row := range rows {
			same := row.id == c.editorID
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", row.ordinal, row.label), checked: same, disabled: same && !inspect})
		}
		if len(rows) == 0 {
			items = append(items, menuItem{title: "没有匹配的来源", disabled: true})
		}
		rename := -1
		if !inspect && !c.remoteEditor && c.editorID != "" {
			rename = len(items)
			items = append(items, menuItem{title: "重命名当前本地来源…"})
		}
		create := len(items)
		if !inspect && c.editorID != "" {
			items = append(items, menuItem{title: "新建空白本地来源…"})
		}
		i := menu(items)
		if !current() || i < 0 || i >= len(items) || items[i].disabled {
			return
		}
		if i == create {
			createLocalSource(c, current, actionForm, save, showError)
			return
		}
		if i == rename {
			renameLocalSource(c, current, actionForm, save, showError)
			return
		}
		switch i {
		case 3:
			inspect = !inspect
			continue
		case 1:
			query = search(query)
			continue
		case 2:
			query = ""
			continue
		}
		row := rows[i-start]
		if inspect {
			use := browseSourceResources(c, row, current, menu, func(q string) string { return numberedSearch(q, "搜索来源资源", "原编号、名称或类型") }, referenceSearch)
			if current() && use.kind != "" {
				openLineUse(c, use)
				return
			}
			continue
		}
		note := "新增线路和规则将保存到该本地来源。"
		if c.sources[row.ordinal-1].Remote {
			note = "订阅来源只读。新增线路或规则前请切回本地来源。"
		}
		body := fmt.Sprintf("当前编辑来源　%s\n切换到第 %d 项　%s\n\n%s\n保留当前场景和自动选择，不联网。确认切换？", c.editor, row.ordinal, row.label, note)
		if !confirm(body) {
			continue
		}
		if current() {
			save(catalogEdit{op: "selectSource", index: row.ordinal - 1, id: row.id})
		}
		return
	}
}

func createLocalSource(c catalog, current func() bool, form func(uintptr, string, string, []formField, string) bool, save func(catalogEdit), report func(error)) {
	if c.editorID == "" {
		return
	}
	change := catalogEdit{op: "createSource", id: c.editorID, index: len(c.sources)}
	hint := fmt.Sprintf("将新增第 %d 项并设为编辑来源。F3 新线路和 F8 新规则将保存到这里。保留当前场景和自动选择。", change.index+1)
	sourceNameForm(change, "新建空白本地来源", hint, "新建并选用", current, form, save, report)
}

func renameLocalSource(c catalog, current func() bool, form func(uintptr, string, string, []formField, string) bool, save func(catalogEdit), report func(error)) {
	for i, src := range c.sources {
		if src.ID != c.editorID || src.ID == "" || src.Remote || c.remoteEditor {
			continue
		}
		hint := fmt.Sprintf("当前来源第 %d 项 · 线路 %d · 规则集 %d。只改名称，保留场景和引用。", i+1, src.Lines, src.Rules)
		change := catalogEdit{op: "renameSource", index: i, id: src.ID, name: src.Name}
		sourceNameForm(change, "重命名当前本地来源", hint, "保存", current, form, save, report)
		return
	}
}

func sourceNameForm(change catalogEdit, title, hint, action string, current func() bool, form func(uintptr, string, string, []formField, string) bool, save func(catalogEdit), report func(error)) {
	fields := []formField{{Label: "来源名称", Value: change.name}}
	for current() && form(tray.hwnd, title, hint, fields, action) {
		if !current() {
			return
		}
		if !sourceNameValid(fields[0].Value) {
			report(errSourceName)
			continue
		}
		if name := strings.TrimSpace(fields[0].Value); name != change.name {
			change.name = name
			save(change)
		}
		return
	}
}

func removeCurrentSource() {
	c, dir, phase := tray.catalog, tray.options.dir, tray.phase
	current := func() bool {
		return !tray.quitting && !tray.previewLocked && dir != "" && tray.options.dir == dir && tray.canStart() && phase == tray.phase && c.revision == tray.catalog.revision
	}
	if tray.menu || !current() || c.remoteEditor {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	s, err := loadStore(dir)
	if err != nil {
		showError(errLibrary)
		return
	}
	after, err := c.reviewSourceRemoval(s, current, func(body string) bool { return message("移除当前本地来源", body, 0x134) })
	if err != nil {
		if current() {
			if blocked, ok := err.(sourceBlockers); ok {
				use := chooseSourceBlocker(c, blocked, current, pick, referenceSearch)
				if current() && use.kind != "" {
					openLineUse(c, use)
				}
				return
			}
			showError(err)
			if err == errChanged {
				reloadCatalog()
			}
		}
		return
	}
	if after.revision != c.revision {
		tray.catalog = after
		refreshTray()
	}
}

func chooseSourceBlocker(c catalog, blocked sourceBlockers, current func() bool, menu func([]menuItem) int, search func(string) string) lineUse {
	items := []menuItem{{title: blocked.Error() + "，选择一项查看引用", disabled: true}, {title: "返回"}}
	for _, b := range blocked {
		items = append(items, menuItem{title: b.title})
	}
	for current() {
		i := menu(items)
		if !current() || i < 2 || i >= len(items) {
			break
		}
		b := blocked[i-2]
		uses := b.lineUses
		if b.ruleID != "" {
			uses = c.ruleUses(b.ruleID)
		}
		use := chooseReference(c, b.title, uses, menu, search)
		if current() && use.kind != "" {
			return use
		}
	}
	return lineUse{}
}
