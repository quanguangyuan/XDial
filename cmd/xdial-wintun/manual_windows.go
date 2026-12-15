package main

import (
	"fmt"
	"strings"
)

func currentLibrary() (string, error) {
	if previewOnly() {
		return tray.sample, nil
	}
	store, err := loadStore(tray.options.dir)
	if err != nil {
		return "", errLibrary
	}
	lib, err := store.Text()
	if err != nil {
		return "", errLibrary
	}
	return lib, nil
}

func manualMenu() {
	if tray.menu || formDraft != nil {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false; refreshTray() }()
	c := tray.catalog
	hint := "断开时可编辑本地手动规则 · F6 映射 · F7 预览"
	if previewOnly() {
		hint = "临时示例 · 退出后丢弃 · F6 映射 · F7 预览"
	}
	if !tray.canStart() {
		hint = "连接期间只读"
	}
	r, ok := chooseRule(c, "", hint, pick, ruleSearch)
	if !ok {
		return
	}
	if r.id == "" {
		manualForm(catalogEdit{op: "manualRule", enabled: true}, 0)
		return
	}
	locked := !tray.canStart() || !r.editable
	actions := []menuItem{{title: "编辑手动规则…", disabled: locked}, {title: "查看引用场景…"}, {title: "删除规则…", disabled: locked || r.refs > 0}, {title: "复制手动规则…", disabled: locked}}
	actions = append(actions, menuItem{title: "添加到场景映射…", disabled: !tray.canStart() || !r.enabled})
	actions = append(actions, menuItem{title: "跨场景更换出口…", disabled: !tray.canStart() || r.refs == 0})
	switch pick(actions) {
	case 5:
		changeRuleOutlets(c, r, pick, func(q string) string {
			return numberedSearch(q, "搜索规则引用", "引用编号、场景或线路")
		}, actionForm, message, changeOnce)
	case 4:
		addRuleMapping(c, r, pick, sceneFilterSearch, actionForm, message, changeOnce)
	case 0:
		lib, err := currentLibrary()
		if err != nil {
			showError(err)
			return
		}
		e, err := c.manualDraft(lib, r.id)
		if err != nil {
			showError(err)
			return
		}
		manualForm(e, r.refs)
	case 1:
		uses := c.ruleUses(r.id)
		if len(uses) == 0 {
			message("引用场景", "尚未绑定。可选择“添加到场景映射”或按 F6。", 0x40)
			return
		}
		openLineUse(c, chooseReference(c, r.label, uses, pick, referenceSearch))
	case 3:
		showRuleCopy(c, r, actionForm, applyChange, showError)
	case 2:
		if message("删除规则", "确认删除未被引用的规则“"+r.label+"”？", 0x134) {
			changeOnce(catalogEdit{op: "removeRule", id: r.id})
		}
	}
}

func manualForm(e catalogEdit, refs int) {
	title := "编辑手动规则"
	if e.id == "" {
		title = "新建手动规则"
	}
	fields := manualFields(e, refs)
	hint := "每行一项或用逗号分隔。保存后用 F6 绑定场景，F7 预览。"
	if refs > 0 {
		hint = fmt.Sprintf("已有 %d 处引用，修改会影响相关场景。每行一项或用逗号分隔。", refs)
	}
	resourceForm(e, title, hint, fields, func(e *catalogEdit, fields []formField) bool {
		if fields[3].Selected < 0 || fields[4].Selected < 0 || fields[4].Selected > 1 {
			return false
		}
		e.name = strings.TrimSpace(fields[0].Value)
		e.domains, e.networks = fields[1].Value, fields[2].Value
		e.enabled = fields[3].Selected == 0
		e.invert = fields[4].Selected == 1
		return true
	}, editForm, applyChange, showError)
}

func manualFields(e catalogEdit, refs int) []formField {
	state := 0
	if !e.enabled {
		state = 1
	}
	mode := 0
	if e.invert {
		mode = 1
	}
	return []formField{{Label: "规则名称", Value: e.name}, {Label: "域名后缀（例如 example.org）", Value: e.domains, Multiline: true}, {Label: "IP 或网段（例如 192.0.2.0/24）", Value: e.networks, Multiline: true}, {Label: "状态", Choices: []string{"启用", "停用"}, Selected: state, ReadOnly: refs > 0 && e.enabled}, {Label: "匹配方式", Choices: []string{"匹配所列条件", "排除所列 IPv4 网段，仅匹配范围外的地址"}, Selected: mode}}
}

func showRuleCopy(c catalog, r ruleRow, form func(uintptr, string, string, []formField, string) bool, save func(catalogEdit) error, report func(error)) {
	if !r.editable || r.id == "" {
		return
	}
	used := make(map[string]bool, len(c.rules))
	for _, rule := range c.rules {
		used[strings.ToLower(rule.name)] = true
	}
	change := catalogEdit{op: "copyRule", id: r.id, name: suggestedCopyName(r.name, used)}
	showCopyForm(c, change, "复制手动规则 · "+r.label, "默认保存到原来源。保留条件、匹配方式和启用状态，需在 F6 另行绑定。", errRuleCopyName, form, save, report)
}

func addRuleMapping(c catalog, r ruleRow, menu func([]menuItem) int, search func(string) string, form func(uintptr, string, string, []formField, string) bool, notify func(string, string, uintptr) bool, save func(catalogEdit)) {
	dir, phase := tray.options.dir, tray.phase
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && tray.options.dir == dir && tray.catalog.revision == c.revision
	}
	if !current() || r.id == "" || !r.enabled {
		return
	}
	for i, rule := range c.rules {
		if rule.id != r.id || !rule.enabled {
			continue
		}
		label := fmt.Sprintf("F8 第 %d 项 · %s", i+1, rule.label)
		sc := pickRoutingScene(c, "添加映射 · "+label, "bindRule", r.id, menu, search).scene
		if !current() || sc.id == "" || c.ruleBindingBlock(sc.id, r.id) != "" {
			return
		}
		editSingleOutlet(c, catalogEdit{op: "addBinding", id: sc.id, ruleID: r.id}, nil, label, form, notify, func(e catalogEdit) {
			if current() {
				save(e)
			}
		})
		return
	}
}
