package main

import (
	"fmt"
	"strings"
	"time"
)

// sourceMenu is the toolbar configuration picker, the Mac ProfileNavigation
// popover: 选择配置 lists every configuration with a check on the edited
// one, then 修改 for it, then 添加配置. Choosing a row only changes which
// configuration is edited; the scene and automatic selection stay.
func sourceMenu() {
	if tray.menu || tray.previewLocked || previewOnly() || !tray.canStart() {
		return
	}
	c, phase, dir := tray.catalog, tray.phase, tray.options.dir
	current := func() bool {
		return !tray.quitting && !tray.previewLocked && dir != "" && tray.options.dir == dir && tray.canStart() && phase == tray.phase && c.revision == tray.catalog.revision
	}
	tray.menu = true
	action := chooseProfile(c, subs.running, pick, current, changeOnce)
	tray.menu = false
	if !current() {
		return
	}
	switch action {
	case "edit":
		manageProfile()
	case "create":
		tray.menu = true
		createLocalSource(c, current, actionForm, changeOnce, showError)
		tray.menu = false
	case "import":
		importLocal(false)
	case "subscribe":
		addSubscription()
	}
}

func chooseProfile(c catalog, fetching bool, menu func([]menuItem) int, current func() bool, save func(catalogEdit)) string {
	items := []menuItem{{title: "选择配置", disabled: true}}
	for _, src := range c.sources {
		title := src.Name
		if src.Remote {
			title += " · 订阅"
		}
		items = append(items, menuItem{title: title, checked: src.ID == c.editorID})
	}
	edit := len(items)
	items = append(items,
		menuItem{title: tr("修改「"+c.editorName()+"」…", "Edit “"+c.editorName()+"”…"), disabled: c.editorID == ""},
		menuItem{},
		menuItem{title: "添加配置", disabled: true},
		menuItem{title: "新建空白配置…", disabled: c.editorID == ""},
		menuItem{title: "从文件导入…"},
		menuItem{title: "从链接订阅…", disabled: fetching})
	i := menu(items)
	if !current() || i < 1 || i >= len(items) || items[i].disabled {
		return ""
	}
	if i < edit {
		if src := c.sources[i-1]; src.ID != c.editorID {
			save(catalogEdit{op: "selectSource", index: i - 1, id: src.ID})
		}
		return ""
	}
	return map[int]string{edit: "edit", edit + 3: "create", edit + 4: "import", edit + 5: "subscribe"}[i]
}

// manageProfile is the Mac 修改配置 sheet for the edited configuration, as a
// menu: name, subscription updates, its lines and rules, export and delete.
func manageProfile() {
	c := tray.catalog
	if tray.menu || previewOnly() || tray.previewLocked || !tray.canStart() || c.editorID == "" {
		return
	}
	link, linked := currentSubscription()
	items := []menuItem{{title: tr("修改配置「"+c.editorName()+"」", "Edit Configuration “"+c.editorName()+"”"), disabled: true}}
	var actions []func()
	add := func(title string, disabled bool, f func()) {
		items = append(items, menuItem{title: title, disabled: disabled})
		actions = append(actions, f)
	}
	gap := func() { add("", false, nil) }
	dir, phase := tray.options.dir, tray.phase
	current := func() bool {
		return !tray.quitting && !tray.previewLocked && dir != "" && tray.options.dir == dir && tray.canStart() && phase == tray.phase && c.revision == tray.catalog.revision
	}
	if !c.remoteEditor {
		add("重命名…", false, func() {
			tray.menu = true
			renameLocalSource(c, current, actionForm, changeOnce, showError)
			tray.menu = false
		})
		add("从文件更新…", false, func() { importLocal(true) })
	}
	if linked {
		add(tr("自动更新 · "+refreshLabel(link.RefreshInterval)+"…", "Auto Update · "+uiText(refreshLabel(link.RefreshInterval))+"…"), subs.running, subscriptionSchedule)
		now := "立即更新"
		if subs.running {
			now = "正在更新…"
		}
		add(now, subs.running, refreshCurrentSubscription)
		if link.UpdatedAt != nil {
			at := time.Unix(int64(*link.UpdatedAt)+appleEpoch, 0)
			add(tr("上次更新：", "Last updated: ")+at.Format("2006-01-02 15:04"), true, nil)
		}
	}
	add("查看线路和规则…", false, func() {
		for _, row := range c.sourceChoices() {
			if row.id == c.editorID {
				tray.menu = true
				use := browseSourceResources(c, row, current, pick, func(q string) string { return numberedSearch(q, "搜索来源资源", "原编号、名称或类型") }, referenceSearch)
				tray.menu = false
				if current() && use.kind != "" {
					openLineUse(c, use)
				}
				return
			}
		}
	})
	gap()
	add("导出配置…", false, exportConfig)
	gap()
	// Removing a subscription is not supported on Windows yet.
	add("删除…", c.remoteEditor || len(c.sources) < 2, removeCurrentSource)
	gap()
	add("配置库与连接…", false, setupTray)
	tray.menu = true
	i := pick(items)
	tray.menu = false
	if i < 1 || i >= len(items) || items[i].disabled || actions[i-1] == nil || !current() {
		return
	}
	actions[i-1]()
}

func createLocalSource(c catalog, current func() bool, form func(uintptr, string, string, []formField, string) bool, save func(catalogEdit), report func(error)) {
	if c.editorID == "" {
		return
	}
	change := catalogEdit{op: "createSource", id: c.editorID, index: len(c.sources)}
	hint := fmt.Sprintf("将新增第 %d 项并设为编辑来源。F3 新线路和 F8 新规则将保存到这里。保留当前场景和自动选择。", change.index+1)
	sourceNameForm(change, "新建空白配置", hint, "创建", current, form, save, report)
}

func renameLocalSource(c catalog, current func() bool, form func(uintptr, string, string, []formField, string) bool, save func(catalogEdit), report func(error)) {
	for i, src := range c.sources {
		if src.ID != c.editorID || src.ID == "" || src.Remote || c.remoteEditor {
			continue
		}
		hint := fmt.Sprintf("当前来源第 %d 项 · 线路 %d · 规则集 %d。只改名称，保留场景和引用。", i+1, src.Lines, src.Rules)
		change := catalogEdit{op: "renameSource", index: i, id: src.ID, name: src.Name}
		sourceNameForm(change, "修改配置", hint, "保存", current, form, save, report)
		return
	}
}

func sourceNameForm(change catalogEdit, title, hint, action string, current func() bool, form func(uintptr, string, string, []formField, string) bool, save func(catalogEdit), report func(error)) {
	fields := []formField{{Label: "配置名称", Value: change.name}}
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
