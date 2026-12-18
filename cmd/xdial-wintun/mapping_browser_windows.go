package main

import (
	"fmt"
	"strings"
)

func mappingFilterSearch(query string) string {
	fields := []formField{{Label: "编号、关键词或筛选条件", Value: query}}
	if actionForm(tray.hwnd, "筛选已有映射", "如 #1,3 规则=#2 出口=#4 条件=有。单目标=来源 可定位 VPN 映射，也可填重复、可拨或不可拨。", fields, "筛选") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

func numberedMemberSearch(query string) string {
	return numberedSearch(query, "搜索组内成员", "名称、协议或来源")
}

func numberedSearch(query, title, label string) string {
	fields := []formField{{Label: label, Value: query}}
	if actionForm(tray.hwnd, title, "按原编号输入 #3 或 #1,3，可在空格后加关键词。留空显示全部。", fields, "搜索") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

// Return the original binding index, or len(all) plus 0 for add, 1 for batch replacement, 2 for batch removal, 3 for batch add, 4 for scene default, 5 for batch reorder.
func chooseMappingScope(c catalog, sceneID string, all []memberChoice, focus int, title string, locked, fixed bool, menu func([]menuItem) int, search func(string) string) (int, []memberChoice) {
	reference := 0
	if focus >= 0 && focus < len(all) {
		reference = all[focus].ordinal
	}
	rows := all
	offset := max(0, mappingOffset(rows, reference))
	query := ""
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.catalog.revision == c.revision && phase == tray.phase && sample == previewOnly()
	}
	locked = locked || !tray.canStart()
	source := c.savedVPN(c.scene(sceneID))
	title += " · 单目标 VPN · " + c.vpnOrigin(source)
	if source.lineID != "" && !c.line(source.lineID).usable() {
		title += "（不可拨）"
	}
	for current() {
		page := newMappingPage(rows, offset, reference, source.mapping)
		suffix := "…"
		if query != "" || len(page.nav) > 0 {
			suffix = fmt.Sprintf("（全部结果 %d 条）…", len(rows))
		}
		items := []menuItem{
			{title: title + "…"},
			{title: fmt.Sprintf("搜索已有映射…（%d/%d）", len(rows), len(all)), disabled: len(all) == 0},
			{title: "清除搜索", disabled: query == ""},
			{title: "添加规则映射…", disabled: locked || fixed},
			{title: "批量更换出口" + suffix, disabled: locked || len(all) < 2 || len(rows) == 0},
			{title: "批量移除映射" + suffix, disabled: locked || fixed || len(all) < 2 || len(rows) == 0},
			{title: "批量添加映射…", disabled: locked || fixed || len(c.rules) == 0},
			{title: "批量调整映射顺序" + suffix, disabled: locked || fixed || len(all) < 2 || len(rows) == 0},
		}
		nav := len(items)
		items = append(items, page.nav...)
		start := len(items)
		for _, r := range page.rows {
			label := r.label
			if r.ordinal == reference {
				label = "【引用】" + label
			}
			if source.mapping != 0 && r.ordinal == source.mapping {
				label = "【单目标来源】" + label
			}
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", r.ordinal, label)})
		}
		if len(rows) == 0 {
			empty := "没有匹配的映射"
			if len(all) == 0 {
				empty = "此场景暂无规则映射"
			}
			items = append(items, menuItem{title: empty, disabled: true})
		}
		i := menu(items)
		if i < 0 || i >= len(items) || items[i].disabled || items[i].title == "" || !current() {
			break
		}
		if i >= nav && i < start {
			offset = page.offsets[i-nav]
			continue
		}
		switch i {
		case 0:
			return len(all) + 4, nil
		case 1:
			if next := search(query); next != query && current() {
				query = next
				rows = c.filterMappings(sceneID, all, query)
				offset = max(0, mappingOffset(rows, reference))
			}
		case 2:
			query, rows, offset = "", all, max(0, mappingOffset(all, reference))
		case 7:
			return len(all) + 5, rows
		case 3, 4, 5, 6:
			if tray.canStart() && !tray.quitting {
				return len(all) + i - 3, rows
			}
			return -1, nil
		default:
			// Read-only rows lead directly to the inspector, never the editor.
			return page.rows[i-start].ordinal - 1, nil
		}
	}
	return -1, nil
}

func mappingConfirmation(scene string, all []memberChoice, i, action int) string {
	text := fmt.Sprintf("场景“%s” · 完整列表第 %d 条\n%s\n\n", scene, i+1, all[i].label)
	if action == 3 {
		text += "移除此映射？共享规则和线路将保留。"
	} else {
		j := i - 1
		if action == 2 {
			j = i + 1
		}
		return text + fmt.Sprintf("移到第 %d 条。\n", j+1) + mappingMoveReview(all, i, j)
	}
	return text + "\n\n修改可能改变规则优先级。"
}

func chooseMappingMove(c catalog, sc sceneRow, all []memberChoice, from int, menu func([]menuItem) int, search func(string) string, confirm func(string) bool) (catalogEdit, bool) {
	m := c.mappings[sc.id]
	if m.remote || m.interleaved || len(all) != len(m.bindings) || len(all) < 2 || from < 0 || from >= len(all) {
		return catalogEdit{}, false
	}
	target := func(j int) bindingTarget { b := m.bindings[j]; return bindingTarget{j, b.rule, b.line} }
	var move catalogEdit
	to := chooseMovePosition(c, all, from, "场景“"+c.sceneLabel(sc)+"”", "", c.mappingPositionFilter(sc.id, all), menu, search, func(j int, body string) bool {
		move = catalogEdit{op: "moveBinding", id: sc.id, bindingTargets: []bindingTarget{target(from), target(j)}}
		preview, ok := c.vpnPreview(move)
		return ok && confirm(body+"\n"+mappingMoveReview(all, from, j)+"\n\n"+preview)
	})
	if to < 0 {
		return catalogEdit{}, false
	}
	return move, true
}

func inspectMapping(c catalog, sc sceneRow, index int, menu func([]menuItem) int, search func(string) string) lineUse {
	headers, uses := c.mappingDetails(sc, index)
	if len(headers) == 0 {
		return lineUse{}
	}
	return chooseReference(c, headers[0], uses, menu, search, headers[1:]...)
}

func inspectOutlet(c catalog, sc sceneRow, index int, menu func([]menuItem) int, search func(string) string) lineUse {
	headers, uses := c.outletDetails(sc, index)
	if len(headers) == 0 {
		return lineUse{}
	}
	return chooseReference(c, headers[0], uses, menu, search, headers[1:]...)
}

func inspectReadOnlyMapping(c catalog, sc sceneRow, index int, menu func([]menuItem) int, search func(string) string) lineUse {
	if tray.quitting || tray.catalog.revision != c.revision {
		return lineUse{}
	}
	phase, sample := tray.phase, previewOnly()
	action := menu([]menuItem{{title: "规则详情与引用…"}, {title: "出口详情与引用…"}})
	if tray.quitting || tray.catalog.revision != c.revision || phase != tray.phase || sample != previewOnly() {
		return lineUse{}
	}
	switch action {
	case 0:
		return inspectMapping(c, sc, index, menu, search)
	case 1:
		return inspectOutlet(c, sc, index, menu, search)
	}
	return lineUse{}
}

func defaultOutletMenu(c catalog, sc sceneRow, menu func([]menuItem) int, form func(uintptr, string, string, []formField, string) bool, notify func(string, string, uintptr) bool, save func(catalogEdit)) lineUse {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && c.revision == tray.catalog.revision && phase == tray.phase && sample == previewOnly()
	}
	if sc.id == "" || !current() {
		return lineUse{}
	}
	title := c.sceneLabel(sc) + " · 默认出口"
	if sc.subscriptionDefault {
		menu([]menuItem{{title: title + " · 沿用订阅默认出口，仅可查看", disabled: true}, {title: "返回"}})
		return lineUse{}
	}
	locked := !tray.canStart() || c.mappings[sc.id].remote
	items := []menuItem{{title: title + " · " + c.line(sc.defaultID).label(), disabled: true}, {title: "出口详情与引用…"}, {title: "更换默认出口…", disabled: locked}}
	i := menu(items)
	if !current() {
		return lineUse{}
	}
	if i == 1 {
		headers, uses := c.savedOutletDetails(title, sc.defaultID)
		return chooseReference(c, headers[0], uses, menu, referenceSearch, headers[1:]...)
	}
	if i != 2 || locked {
		return lineUse{}
	}
	editSingleOutlet(c, catalogEdit{op: "defaultOutlet", id: sc.id, lineID: sc.defaultID}, nil, "", form, notify, save)
	return lineUse{}
}

// Keep the original outlet separate from the draft. A rejected preview must
// never become the baseline for the next comparison.
func editSingleOutlet(c catalog, original catalogEdit, all []memberChoice, rule string, form func(uintptr, string, string, []formField, string) bool, notify func(string, string, uintptr) bool, save func(catalogEdit)) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && phase == tray.phase && sample == previewOnly() && c.revision == tray.catalog.revision
	}
	sc := c.scene(original.id)
	m, exists := c.mappings[original.id]
	if !current() || !exists || sc.id == "" || m.remote {
		return
	}
	title := "场景规则映射 · " + c.sceneLabel(sc)
	hint := "普通拨盘仅走 VPN。托盘菜单可按 IPv4 网段连接，直连将被阻断。"
	first := formField{Label: "规则", Value: rule, ReadOnly: true}
	switch original.op {
	case "defaultOutlet":
		if sc.subscriptionDefault || sc.defaultID != original.lineID {
			return
		}
		title = c.sceneLabel(sc) + " · 默认出口"
		hint = "仅更换默认出口，保留规则顺序和自动场景。单目标拨号仍优先使用映射中的 VPN。"
		first.Label, first.Value = "当前默认出口", c.line(sc.defaultID).label()
	case "setBinding":
		i := original.index
		if i < 0 || i >= len(m.bindings) || len(all) != len(m.bindings) || m.bindings[i].rule != original.ruleID || m.bindings[i].line != original.lineID {
			return
		}
		first.Label, first.Value = fmt.Sprintf("第 %d 条映射", i+1), all[i].label
	case "addBinding":
		if m.interleaved {
			return
		}
	default:
		return
	}
	rows := c.outletChoices("")
	if len(rows) == 0 {
		notify("暂无可用出口", "请先启用线路或添加组成员。", 0x40)
		return
	}
	fields := outletFields(first, "出口", rows, original.lineID, false)
	for current() && form(tray.hwnd, title, hint, fields, "下一步") && current() {
		j := fields[2].Selected
		if j < 0 || j >= len(rows) {
			return
		}
		target := rows[j]
		if target.id == original.lineID {
			notify(title, "出口未改变。请选择其他出口或取消。", 0x40)
			continue
		}
		e, body, ok := c.singleOutletDraft(original, all, target)
		if !ok {
			return
		}
		preview, ok := c.vpnPreview(e)
		if !ok {
			return
		}
		if notify(title, body+"\n\n选“否”返回原表单改选。\n"+preview, 0x134) {
			if current() {
				save(e)
			}
			return
		}
	}
}

func reviewOutlet(c catalog, e catalogEdit, body string, confirm func(string) bool, save func(catalogEdit)) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && tray.catalog.revision == c.revision && sample == previewOnly()
	}
	if !current() {
		return
	}
	preview, ok := c.vpnPreview(e)
	if ok && confirm(body+"\n\n"+preview) && current() {
		save(e)
	}
}

func confirmOutlet(c catalog, e catalogEdit, body string) {
	reviewOutlet(c, e, body, func(text string) bool { return message("保存前预览 · "+c.sceneLabel(c.scene(e.id)), text, 0x134) }, changeOnce)
}

func chooseMappingReorder(c catalog, sc sceneRow, all, scope []memberChoice, menu func([]menuItem) int, search func(string) string, confirm func(string) bool) (catalogEdit, bool) {
	m := c.mappings[sc.id]
	if m.remote || m.interleaved || len(all) < 2 || len(all) != len(m.bindings) {
		return catalogEdit{}, false
	}
	rows := make([]memberChoice, len(all))
	order := make([]string, len(all))
	targets := map[string]bindingTarget{}
	for i, b := range m.bindings {
		if all[i].ordinal != i+1 || all[i].id != b.rule {
			return catalogEdit{}, false
		}
		key := fmt.Sprint(i + 1)
		order[i] = key
		rows[i] = memberChoice{key, all[i].label, i + 1}
		targets[key] = bindingTarget{i, b.rule, b.line}
	}
	movable := mappingReorderScope(all, rows, scope)
	if len(movable) == 0 {
		return catalogEdit{}, false
	}
	return chooseRowReorder(c, "场景 · "+c.sceneLabel(sc), order, rows, movable, c.mappingPositionFilter(sc.id, all), menu, search, confirm, func(ids, next []string, _ memberChoice) (catalogEdit, string, bool) {
		e := catalogEdit{op: "reorderBindings", id: sc.id}
		for _, key := range next {
			e.bindingTargets = append(e.bindingTargets, targets[key])
		}
		preview, ok := c.vpnPreview(e)
		if !ok {
			return catalogEdit{}, "", false
		}
		selected := make(map[int]bool, len(ids))
		for _, key := range ids {
			selected[targets[key].index] = true
		}
		return e, "规则优先级 · " + mappingCrossings(all, e.bindingTargets, selected) + "\n\n" + preview, true
	})
}
