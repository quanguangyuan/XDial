package main

import (
	"errors"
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
	switch pick(actions) {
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
		var scenes []menuItem
		var targets []sceneRow
		for n, sc := range c.scenes {
			for j, b := range c.mappings[sc.id].bindings {
				if b.rule == r.id {
					targets = append(targets, sc)
					scenes = append(scenes, menuItem{title: fmt.Sprintf("%d. %s · 映射 %d → %s", n+1, c.sceneLabel(sc), j+1, c.line(b.line).label()), checked: sc.id == c.active})
				}
			}
		}
		if len(scenes) == 0 {
			message("引用场景", "尚未绑定。可按 F6 添加映射。", 0x40)
		} else {
			if i := pick(scenes); i >= 0 {
				mappingMenu(c, targets[i])
			}
		}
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
		title = "新建手动规则 · " + tray.catalog.editor
	}
	fields := manualFields(e, refs)
	hint := "每行一项或用逗号分隔。保存后用 F6 绑定场景，F7 预览。"
	if refs > 0 {
		hint = fmt.Sprintf("已有 %d 处引用，修改会影响相关场景。每行一项或用逗号分隔。", refs)
	}
	for editForm(tray.hwnd, title, hint, fields) {
		if fields[3].Selected < 0 || fields[4].Selected < 0 || fields[4].Selected > 1 {
			return
		}
		e.name = strings.TrimSpace(fields[0].Value)
		e.domains = fields[1].Value
		e.networks = fields[2].Value
		e.enabled = fields[3].Selected == 0
		e.invert = fields[4].Selected == 1
		err := applyChange(e)
		if err == nil {
			return
		}
		showError(err)
		if errors.Is(err, errChanged) {
			reloadCatalog()
			return
		}
		if errors.Is(err, errLocked) {
			return
		}
	}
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
	showCopyForm(c, change, "复制手动规则 · "+r.label, "副本保存在原来源，保留匹配条件、匹配方式和启用状态。可单独编辑，需在 F6 另行绑定场景。", errRuleCopyName, form, save, report)
}
