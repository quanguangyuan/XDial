package main

import (
	"fmt"
	"strings"
)

func chooseBindingBatch(c catalog, sc sceneRow, all []memberChoice, menu func([]menuItem) int, search func(string) string) []bindingTarget {
	return pickBindingBatch(c, sc, all, all, menu, search, nil)
}

func pickBindingBatch(c catalog, sc sceneRow, all, scope []memberChoice, menu func([]menuItem) int, search func(string) string, confirmRemoval func(string) bool) []bindingTarget {
	return reviewBindingBatch(c, sc, all, scope, menu, search, confirmRemoval, "", nil)
}

func reviewBindingBatch(c catalog, sc sceneRow, all, scope []memberChoice, menu func([]menuItem) int, search func(string) string, confirmRemoval func(string) bool, outlet string, review func([]bindingTarget) bool) []bindingTarget {
	m := c.mappings[sc.id]
	removing := confirmRemoval != nil
	if m.remote || removing && m.interleaved || len(all) != len(m.bindings) {
		return nil
	}
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && sample == previewOnly() && c.revision == tray.catalog.revision
	}
	title, action := "批量更换出口", "为已选 %d 条映射选择出口…"
	if removing {
		title, action = "批量移除映射", "核对并移除 %d 条映射…"
	}
	if outlet != "" {
		action = "预览更换 %d 条映射…"
		title = "改用 " + c.line(outlet).label()
		scope = c.differentMappings(sc.id, outlet, all)
	}
	// Only the nested search operates on the F6 results. Previews and
	// remaining counts still need the original, unfiltered positions.
	if len(scope) == 0 {
		return nil
	}
	if len(scope) < len(all) {
		title += fmt.Sprintf(" · 可选 %d/%d 条", len(scope), len(all))
	}
	selected := map[int]bool{}
	query, only, offset := "", false, 0
	for current() {
		rows := c.filterMappings(sc.id, scope, query)
		if only {
			chosen := make([]memberChoice, 0, len(selected))
			for _, row := range rows {
				if selected[row.ordinal-1] {
					chosen = append(chosen, row)
				}
			}
			rows = chosen
		}
		page := newMappingPage(rows, offset, 0, 0)
		selectAll := "全选当前结果"
		if len(page.nav) > 0 {
			selectAll = fmt.Sprintf("全选 %d 条结果（跨页）", len(rows))
		}
		items := []menuItem{
			{title: title + " · " + c.sceneLabel(sc), disabled: true},
			{title: fmt.Sprintf(action, len(selected)), disabled: len(selected) == 0},
			{title: "搜索映射…"}, {title: "清除搜索", disabled: query == ""},
			{title: "仅看已选", checked: only}, {title: selectAll, disabled: only || len(rows) == 0},
			{title: "清空全部选择", disabled: len(selected) == 0}, {title: "取消"}, {},
		}
		nav := len(items)
		items = append(items, page.nav...)
		start := len(items)
		for _, row := range page.rows {
			j := row.ordinal - 1
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", row.ordinal, row.label), checked: selected[j]})
		}
		if len(rows) == 0 {
			items = append(items, menuItem{title: "没有匹配的映射", disabled: true})
		}
		i := menu(items)
		if !current() || i < 0 || i >= len(items) || items[i].disabled || items[i].title == "" {
			return nil
		}
		if i >= nav && i < start {
			offset = page.offsets[i-nav]
			continue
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
				preview, ok := c.vpnPreview(catalogEdit{op: "removeBindings", id: sc.id, bindingTargets: targets})
				if !ok {
					return nil
				}
				if !confirmRemoval(mappingRemovalSummary(c.sceneLabel(sc), all, targets) + "\n\n" + preview) {
					only, query, offset = true, "", 0
					continue
				}
				if !current() {
					return nil
				}
			}
			if review != nil {
				if !review(targets) {
					only, query, offset = true, "", 0
					continue
				}
				if !current() {
					return nil
				}
			}
			return targets
		case 2:
			if next := search(query); next != query {
				query, offset = next, 0
			}
		case 3:
			query, offset = "", 0
		case 4:
			only, query, offset = !only, "", 0
		case 5:
			for _, row := range rows {
				selected[row.ordinal-1] = true
			}
		case 6:
			clear(selected)
			only, offset = false, 0
		case 7:
			return nil
		default:
			j := page.rows[i-start].ordinal - 1
			if selected[j] {
				delete(selected, j)
			} else {
				selected[j] = true
			}
		}
	}
	return nil
}

// Keep the draft inside this one menu session. Returning from either dialog
// reuses the selected original rows. Only the last accepted preview can save.
func editMappingBatch(c catalog, sc sceneRow, all, scope []memberChoice, adding bool, menu func([]menuItem) int, search func(string) string, form func(uintptr, string, string, []formField, string) bool, notify func(string, string, uintptr) bool, save func(catalogEdit)) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && phase == tray.phase && sample == previewOnly() && c.revision == tray.catalog.revision
	}
	m, exists := c.mappings[sc.id]
	if !current() || !exists || m.remote || adding && m.interleaved {
		return
	}
	outlets := c.outletChoices("")
	if len(outlets) == 0 {
		notify("暂无可用出口", "请先启用线路或添加组成员。", 0x40)
		return
	}
	title, label := "批量更换出口", "新出口"
	if adding {
		title, label = "批量添加映射", "统一出口"
	}
	fields := outletFields(formField{Label: "场景", Value: c.sceneLabel(sc), ReadOnly: true}, label, outlets, "", false)
	var accepted catalogEdit
	review := func(ids []string, targets []bindingTarget) bool {
		hint := fmt.Sprintf("已选 %d 条映射。保留条件及顺序。取消返回已选列表。", len(targets))
		if adding {
			hint = fmt.Sprintf("已选 %d 条规则，按 F8 顺序追加。取消返回已选列表。", len(ids))
		}
		if !current() || !form(tray.hwnd, title, hint, fields, "下一步") || !current() {
			return false
		}
		j := fields[2].Selected
		if j < 0 || j >= len(outlets) {
			return false
		}
		target := outlets[j]
		var e catalogEdit
		var body string
		var ok bool
		if adding {
			e, body, ok = c.mappingBatchDraft(sc.id, target, ids)
		} else {
			e, body, ok = c.replacementDraft(sc.id, all, target, targets)
			if !ok {
				notify(title, "已选映射均使用此出口，返回已选列表。", 0x40)
			}
		}
		if !ok {
			return false
		}
		preview, ok := c.vpnPreview(e)
		if !ok || !notify(title, body+"\n\n选“否”返回已选列表。\n"+preview, 0x134) || !current() {
			return false
		}
		accepted = e
		return true
	}
	if adding {
		reviewRuleBatch(c, sc, menu, search, func(ids []string) bool { return review(ids, nil) })
	} else {
		reviewBindingBatch(c, sc, all, scope, menu, search, nil, "", func(targets []bindingTarget) bool { return review(nil, targets) })
	}
	if accepted.op != "" && current() {
		save(accepted)
	}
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
	body.WriteString("\n\n保留共享规则、线路和其他场景。")
	return body.String()
}

func chooseRulesForBatch(c catalog, sc sceneRow, menu func([]menuItem) int, search func(string) string) []string {
	return reviewRuleBatch(c, sc, menu, search, nil)
}
func reviewRuleBatch(c catalog, sc sceneRow, menu func([]menuItem) int, search func(string) string, confirm func([]string) bool) []string {
	m, ok := c.mappings[sc.id]
	if !ok || m.remote || m.interleaved {
		return nil
	}
	var options memberOptions
	for _, v := range c.ruleChoices(sc.id) {
		row := memberChoice{v.rule.id, v.rule.label, v.ordinal}
		if v.available() {
			options.available = append(options.available, row)
		} else {
			if v.boundAt > 0 {
				row.label += fmt.Sprintf(" · 已绑定到第 %d 条映射", v.boundAt)
			}
			options.blocked = append(options.blocked, row)
		}
	}
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && sample == previewOnly() && c.revision == tray.catalog.revision
	}
	return reviewBatch(options, func(items []menuItem) int {
		if !current() {
			return -1
		}
		i := menu(items)
		if !current() {
			return -1
		}
		return i
	}, search, confirm, c.sceneLabel(sc))
}
