package main

import (
	"fmt"
	"strings"
)

func chooseBindingBatch(c catalog, sc sceneRow, all []memberChoice, menu func([]menuItem) int, search func(string) string) []bindingTarget {
	return pickBindingBatch(c, sc, all, menu, search, nil)
}

func pickBindingBatch(c catalog, sc sceneRow, all []memberChoice, menu func([]menuItem) int, search func(string) string, confirmRemoval func(string) bool) []bindingTarget {
	m := c.mappings[sc.id]
	removing := confirmRemoval != nil
	if m.remote || removing && m.interleaved || len(all) != len(m.bindings) {
		return nil
	}
	sample := previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && sample == previewOnly() && c.revision == tray.catalog.revision
	}
	title, action := "批量更换出口", "为已选 %d 条映射选择出口…"
	if removing {
		title, action = "批量移除映射", "核对并移除 %d 条映射…"
	}
	selected := map[int]bool{}
	query, only := "", false
	for current() {
		rows := filterMembers(all, query, nil, false)
		items := []menuItem{
			{title: title + " · " + c.sceneLabel(sc), disabled: true},
			{title: fmt.Sprintf(action, len(selected)), disabled: len(selected) == 0},
			{title: "搜索映射…"}, {title: "清除搜索", disabled: query == ""},
			{title: "仅看已选", checked: only}, {title: "全选当前结果", disabled: only || len(rows) == 0},
			{title: "清空全部选择", disabled: len(selected) == 0}, {title: "取消"}, {},
		}
		start := len(items)
		var indexes []int
		for _, row := range rows {
			j := row.ordinal - 1
			if only && !selected[j] {
				continue
			}
			indexes = append(indexes, j)
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", row.ordinal, row.label), checked: selected[j]})
		}
		if len(indexes) == 0 {
			items = append(items, menuItem{title: "没有匹配的映射", disabled: true})
		}
		i := menu(items)
		if !current() || i < 0 || i >= len(items) || items[i].disabled || items[i].title == "" {
			return nil
		}
		switch i {
		case 1:
			var targets []bindingTarget
			for j, b := range m.bindings {
				if selected[j] {
					targets = append(targets, bindingTarget{j, b.rule, b.line})
				}
			}
			if removing {
				if !confirmRemoval(mappingRemovalSummary(c.sceneLabel(sc), all, targets)) {
					only, query = true, ""
					continue
				}
				if !current() {
					return nil
				}
			}
			return targets
		case 2:
			query = search(query)
		case 3:
			query = ""
		case 4:
			only = !only
			query = ""
		case 5:
			for _, j := range indexes {
				selected[j] = true
			}
		case 6:
			clear(selected)
			only = false
		case 7:
			return nil
		default:
			j := indexes[i-start]
			if selected[j] {
				delete(selected, j)
			} else {
				selected[j] = true
			}
		}
	}
	return nil
}

func replaceMappingOutlets(c catalog, sc sceneRow, all []memberChoice) {
	targets := chooseBindingBatch(c, sc, all, pick, mappingSearch)
	if len(targets) == 0 {
		return
	}
	outlets := c.outletChoices("")
	if len(outlets) == 0 {
		message("暂无可用出口", "请先启用线路或添加组成员。", 0x40)
		return
	}
	scene := c.sceneLabel(sc)
	fields := outletFields(formField{Label: "场景", Value: scene, ReadOnly: true}, "新出口", outlets, "", false)
	if !actionForm(tray.hwnd, "批量更换出口", fmt.Sprintf("已选 %d 条映射。保留规则条件及顺序，下一步确认后保存。", len(targets)), fields, "下一步") {
		return
	}
	j := fields[2].Selected
	if j < 0 || j >= len(outlets) {
		return
	}
	target := outlets[j]
	var changes []bindingTarget
	var lines strings.Builder
	for _, b := range targets {
		if b.line == target.id {
			continue
		}
		changes = append(changes, b)
		if len(changes) <= 8 {
			fmt.Fprintf(&lines, "\n%d. %s", b.index+1, all[b.index].label)
		}
	}
	if len(changes) == 0 {
		message("批量更换出口", "已选映射均使用此出口，未修改配置。", 0x40)
		return
	}
	if len(changes) > 8 {
		fmt.Fprintf(&lines, "\n另有 %d 条", len(changes)-8)
	}
	body := fmt.Sprintf("场景“%s”中 %d 条映射将改用 %d. %s，跳过 %d 条相同出口。\n%s\n\n仅保存配置，不立即分流。可能改变下次拨号使用的 VPN。确认保存？", scene, len(changes), target.ordinal, target.label, len(targets)-len(changes), lines.String())
	if !message("批量更换出口", body, 0x134) || tray.quitting || !tray.canStart() {
		return
	}
	if tray.catalog.revision != c.revision {
		showError(errChanged)
		return
	}
	changeOnce(catalogEdit{op: "setBindings", id: sc.id, lineID: target.id, bindingTargets: changes})
}

func mappingRemovalSummary(scene string, all []memberChoice, targets []bindingTarget) string {
	var body strings.Builder
	fmt.Fprintf(&body, "从场景“%s”移除 %d 条映射，保留 %d 条？\n", scene, len(targets), len(all)-len(targets))
	for i, target := range targets {
		if i == 8 {
			fmt.Fprintf(&body, "\n另有 %d 条，选“否”返回已选列表核对。", len(targets)-i)
			break
		}
		row := all[target.index]
		fmt.Fprintf(&body, "\n%d. %s", row.ordinal, row.label)
	}
	if len(targets) == len(all) {
		body.WriteString("\n\n将清空此场景的映射，保留默认出口。")
	}
	body.WriteString("\n\n保留共享规则、线路和其他场景。仅保存配置，可能改变下次拨号使用的 VPN。")
	return body.String()
}
