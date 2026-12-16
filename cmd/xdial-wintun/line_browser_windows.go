package main

import (
	"errors"
	"fmt"
	"strings"
)

func lineBrowserSearch(query string) string {
	fields := []formField{{Label: "编号、名称、来源或筛选条件", Value: query}}
	if actionForm(tray.hwnd, "筛选线路", "空格组合，如 #2,5 状态=启用 协议=vpn 单目标=映射。单目标可选来源、默认或映射。引用只统计已保存的直接引用。", fields, "筛选") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

// Resolve a filtered result by its original row in the same catalog snapshot.
func browseLines(c catalog, locked bool, menu func([]menuItem) int, search func(string) string, create func(sceneRow)) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.catalog.revision == c.revision && phase == tray.phase && sample == previewOnly()
	}
	all := c.lineChoices()
	query := ""
	selected := c.selected().id
	for current() {
		rows := c.filterLines(all, query)
		title := "线路管理 · 勾选表示场景单目标 VPN"
		if locked {
			title = "连接期间只读 · 显示已保存的引用"
		}
		suffix := "…"
		if query != "" {
			suffix = fmt.Sprintf("（筛选结果 %d 条）…", len(rows))
		}
		items := []menuItem{
			{title: title, disabled: true},
			{title: fmt.Sprintf("搜索线路…（%d/%d）", len(rows), len(all))},
			{title: "清除搜索", disabled: query == ""},
			{title: "新增 VPN 线路…", disabled: locked},
			{title: "全部线路测速范围（仅预览）…"},
			{title: "当前列表测速范围（仅预览）…", disabled: len(rows) == 0},
			{title: "多选线路新建组" + suffix, disabled: locked || len(rows) == 0},
			{title: "多选线路加入已有组" + suffix, disabled: locked || len(rows) == 0 || len(c.groups) == 0},
		}
		start := len(items)
		for _, row := range rows {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s · %d 处直接引用", row.ordinal, row.label, len(c.lineUses[row.id])), checked: row.id == selected})
		}
		if len(rows) == 0 {
			items = append(items, menuItem{title: "没有匹配的线路", disabled: true})
		}
		i := menu(items)
		if i < 0 || i >= len(items) || items[i].disabled || items[i].title == "" || !current() {
			return
		}
		switch i {
		case 1:
			query = search(query)
			continue
		case 2:
			query = ""
			continue
		case 3:
			if tray.canStart() {
				showVPNForm(lineRow{})
			}
			return
		case 4:
			showLatencyScope("全部线路", c.latencyScope(all))
			continue
		case 7:
			appendLinesToGroup(c, rows, menu, memberSearch, groupBrowserSearch, func(body string) bool { return message("批量加入线路组", body, 0x134) }, changeOnce)
			return
		case 6:
			if !locked && tray.phase == phase && sample == previewOnly() {
				createLineGroup(c, rows, menu, memberSearch, actionForm, func(body string) bool { return message("新建线路组", body, 0x134) }, applyChange, showError)
			}
			return
		case 5:
			showLatencyScope("当前列表", c.latencyScope(rows))
			continue
		}
		l := c.lines[rows[i-start].ordinal-1]
		actions := lineActions(l, locked)
		batchIndex := len(actions)
		if !locked && l.canStartScene() {
			actions = append(actions, menuItem{title: "批量设置场景默认出口…"})
		}
		migrationIndex := len(actions)
		if !locked {
			for _, use := range c.lineUses[l.id] {
				if use.kind == "mapping" {
					actions = append(actions, menuItem{title: "跨场景迁移此线路的映射…"})
					break
				}
			}
		}
		groupIndex := len(actions)
		if !locked {
			for _, u := range c.lineUses[l.id] {
				if u.kind == "group" {
					if len(actions) == groupIndex {
						actions = append(actions, menuItem{title: "跨组替换此成员…"})
					} else {
						actions = append(actions, menuItem{title: "从多个组移除此成员…"})
						if memberType(l.kind) && l.canStartScene() {
							actions[7].title = "设为所在组的固定出口（可多选）…"
						}
						break
					}
				}
			}
		}
		a := menu(actions)
		if a < 0 {
			continue
		}
		if a >= len(actions) || actions[a].disabled || !current() {
			return
		}
		if a == groupIndex+1 {
			removeGroupSlots(c, rows[i-start], menu, groupSearch, message, changeOnce)
			return
		}
		if a == groupIndex {
			changeGroupSlots(c, rows[i-start], menu, groupSearch, actionForm, message, changeOnce)
			return
		}
		if a == migrationIndex {
			changeMappingOutlets(c, ruleRow{}, rows[i-start], menu, outletReferenceSearch, actionForm, message, changeOnce)
			return
		}
		if a == batchIndex {
			changeSceneDefaults(c, rows[i-start], menu, sceneFilterSearch, message, changeOnce)
			return
		}
		switch a {
		case 0:
			if use := chooseLineReferences(c, l, menu, referenceSearch); use.kind != "" {
				openLineUse(c, use)
				return
			}
		case 1:
			message("单条出口预览", c.latencyExit(l.id).description(), 0x40)
		case 2:
			if !locked && tray.canStart() && tray.phase == phase && !tray.quitting && sample == previewOnly() && l.canStartScene() {
				create(sceneRow{defaultID: l.id})
			}
			return
		case 3, 4, 5:
			if !locked && tray.phase == phase && sample == previewOnly() {
				confirm := func(body string) bool { return message("保存前预览 · 场景线路", body, 0x134) }
				switch a {
				case 3:
					setSceneOutlet(c, rows[i-start], menu, sceneFilterSearch, confirm, changeOnce)
				case 4:
					addLineMappings(c, rows[i-start], menu, sceneFilterSearch, ruleSearch, confirm, changeOnce)
				case 5:
					replaceLineMappings(c, rows[i-start], menu, sceneFilterSearch, mappingFilterSearch, confirm, changeOnce)
				}
			}
			return
		case 6:
			if memberType(l.kind) {
				if !locked && tray.phase == phase && sample == previewOnly() {
					addLineToGroup(c, rows[i-start], menu, groupSearch, func(body string) bool { return message("加入线路组", body, 0x134) }, changeOnce)
				}
			} else if tray.canStart() {
				showVPNForm(l)
			}
			return
		case 9:
			if !locked {
				editLineGroup(c, rows[i-start], removeGroupMember, menu, groupSearch, nil, func(body string) bool { return message("从指定组移除", body, 0x134) }, changeOnce)
			}
			return
		case 8:
			if !locked {
				editLineGroup(c, rows[i-start], replaceGroupMember, menu, groupSearch, memberSearch, func(body string) bool { return message("替换组成员", body, 0x134) }, changeOnce)
			}
			return
		case 7:
			if memberType(l.kind) {
				if !locked && tray.phase == phase && sample == previewOnly() {
					if len(actions) > groupIndex+1 {
						fixGroupSlots(c, rows[i-start], menu, groupSearch, message, changeOnce)
						return
					}
					editLineGroup(c, rows[i-start], fixGroupOutlet, menu, groupSearch, nil, func(body string) bool { return message("设为固定出口", body, 0x134) }, changeOnce)
				}
				return
			}
			if tray.canStart() && message("删除线路", "确定删除未使用的线路“"+l.label()+"”？", 0x134) && tray.catalog.revision == c.revision {
				changeOnce(catalogEdit{op: "removeVPN", id: l.id})
				return
			}
		}
	}
}

func lineActions(l lineRow, locked bool) []menuItem {
	items := []menuItem{{title: fmt.Sprintf("查看引用（直接 %d 处）…", l.refs)}, {title: "单条出口预览…"}}
	if locked {
		return items
	}
	items = append(items, menuItem{title: "用此线路新建场景…", disabled: !l.canStartScene()}, menuItem{title: "设为已有场景的默认出口…", disabled: !l.canStartScene()}, menuItem{title: "用此线路批量添加规则映射…", disabled: !l.canStartScene()}, menuItem{title: "将已有映射改用此线路…", disabled: !l.canStartScene()})
	if memberType(l.kind) {
		items = append(items, menuItem{title: "加入已有线路组…", disabled: !l.canStartScene()}, menuItem{title: "设为所在组的固定出口…", disabled: !l.canStartScene()}, menuItem{title: "用此线路替换组成员…", disabled: !l.canStartScene()}, menuItem{title: "从所在组移除…"})
	} else if l.kind == "vpn" && !l.remote {
		items = append(items, menuItem{title: "编辑 VPN 线路…"}, menuItem{title: "删除线路…", disabled: l.refs > 0 || l.protected})
	}
	return items
}

func chooseLineReferences(c catalog, l lineRow, menu func([]menuItem) int, search func(string) string) lineUse {
	uses := c.lineBrowserUses(l.id)
	direct := len(c.lineUses[l.id])
	if len(uses) == direct {
		return chooseReference(c, l.label(), uses, menu, search)
	}
	title := fmt.Sprintf("%s · 直接引用 %d 处 · 经线路组 %d 处（按已保存配置）", l.label(), direct, len(uses)-direct)
	return browseReferences(c, title, "暂无引用", uses, menu, search)
}

func chooseLineUse(c catalog, l lineRow, menu func([]menuItem) int) lineUse {
	return chooseReference(c, l.label(), c.lineUses[l.id], menu, referenceSearch)
}

// Follow group and scene references iteratively. Following a reference never selects
// a member or a scene. All edits still use the original guarded editors.
func openLineUse(c catalog, use lineUse) {
	for !tray.quitting && tray.catalog.revision == c.revision && use.kind != "" {
		if use.kind == "group" {
			var next lineUse
			for _, g := range c.groups {
				if g.id == use.owner {
					next = groupMenu(c, g, use.index)
					break
				}
			}
			use = next
			continue
		}
		sc := c.scene(use.owner)
		if sc.id == "" {
			return
		}
		if use.kind == "default" && tray.canStart() && !c.mappings[sc.id].remote {
			showSceneForm(sc)
			return
		}
		use = mappingStep(c, sc, use.index)
	}
}

func setSceneOutlet(c catalog, line memberChoice, menu func([]menuItem) int, search func(string) string, confirm func(string) bool, save func(catalogEdit)) {
	phase, sample := tray.phase, previewOnly()
	if tray.quitting || !tray.canStart() || c.revision != tray.catalog.revision || line.ordinal < 1 || line.ordinal > len(c.lines) {
		return
	}
	l := c.lines[line.ordinal-1]
	if l.id != line.id || !l.canStartScene() {
		return
	}
	target := fmt.Sprintf("F3 第 %d 条 · %s", line.ordinal, l.label())
	choice := pickRoutingScene(c, "设为默认出口 · "+target, "defaultOutlet", l.id, menu, search)
	if choice.scene.id == "" || phase != tray.phase || sample != previewOnly() {
		return
	}
	edit, body, ok := c.sceneOutletChange(choice.scene.id, line.id)
	if ok {
		reviewOutlet(c, edit, body, confirm, save)
	}
}

func addLineMappings(c catalog, target memberChoice, menu func([]menuItem) int, findScene, findRule func(string) string, confirm func(string) bool, save func(catalogEdit)) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && sample == previewOnly() && tray.catalog.revision == c.revision
	}
	if !current() || target.ordinal < 1 || target.ordinal > len(c.lines) {
		return
	}
	l := c.lines[target.ordinal-1]
	if l.id != target.id || !l.canStartScene() {
		return
	}
	hint := fmt.Sprintf("批量添加映射 · F3 第 %d 条 · %s", target.ordinal, l.label())
	sc := pickRoutingScene(c, hint, "addBindings", l.id, menu, findScene).scene
	if !current() || sc.id == "" {
		return
	}
	var draft catalogEdit
	ids := reviewRuleBatch(c, sc, menu, findRule, func(ids []string) bool {
		if !current() {
			return false
		}
		e, body, ok := c.mappingBatchDraft(sc.id, target, ids)
		if !ok {
			return false
		}
		preview, ok := c.vpnPreview(e)
		if !ok || !confirm(body+"\n\n"+preview) {
			return false
		}
		draft = e
		return true
	})
	if len(ids) > 0 && current() {
		save(draft)
	}
}

func replaceLineMappings(c catalog, target memberChoice, menu func([]menuItem) int, findScene, findMapping func(string) string, confirm func(string) bool, save func(catalogEdit)) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && sample == previewOnly() && tray.catalog.revision == c.revision
	}
	if !current() || target.ordinal < 1 || target.ordinal > len(c.lines) {
		return
	}
	l := c.lines[target.ordinal-1]
	if l.id != target.id || !l.canStartScene() {
		return
	}
	hint := fmt.Sprintf("批量更换出口 · F3 第 %d 条 · %s", target.ordinal, l.label())
	sc := pickRoutingScene(c, hint, "setBindings", l.id, menu, findScene).scene
	if !current() || sc.id == "" {
		return
	}
	labels := map[string]string{}
	for _, r := range c.rules {
		labels[r.id] = r.label
	}
	all := c.mappingChoices(sc.id, labels)
	var draft catalogEdit
	chosen := reviewBindingBatch(c, sc, all, all, menu, findMapping, nil, l.id, func(rows []bindingTarget) bool {
		if !current() {
			return false
		}
		e, body, ok := c.replacementDraft(sc.id, all, target, rows)
		if !ok {
			return false
		}
		preview, ok := c.vpnPreview(e)
		if !ok || !confirm(body+"\n\n"+preview) {
			return false
		}
		draft = e
		return true
	})
	if len(chosen) > 0 && current() {
		save(draft)
	}
}

func addLineToGroup(c catalog, target memberChoice, menu func([]menuItem) int, search func(string) string, confirm func(string) bool, save func(catalogEdit)) {
	editLineGroup(c, target, appendGroupMember, menu, search, nil, confirm, save)
}

type lineGroupAction int

const (
	appendGroupMember lineGroupAction = iota
	fixGroupOutlet
	replaceGroupMember
	removeGroupMember
)

func editLineGroup(c catalog, target memberChoice, mode lineGroupAction, menu func([]menuItem) int, search, searchMember func(string) string, confirm func(string) bool, save func(catalogEdit)) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && sample == previewOnly() && tray.catalog.revision == c.revision
	}
	if !current() || target.ordinal < 1 || target.ordinal > len(c.lines) {
		return
	}
	l := c.lines[target.ordinal-1]
	if l.id == "" || l.id != target.id || !memberType(l.kind) || (mode != removeGroupMember && !l.canStartScene()) {
		return
	}
	var all []memberChoice
	var blocked map[string]string
	action := "加入线路组"
	if mode == removeGroupMember {
		action = "从所在组移除"
		all, blocked = c.removalDestinations(l.id)
	} else if mode == fixGroupOutlet {
		action = "设为固定出口"
		all, blocked = c.fixedDestinations(l.id)
	} else {
		all, blocked = c.memberDestinations(l)
		if mode == replaceGroupMember {
			action = "用此线路替换组成员"
			for _, g := range c.groups {
				if len(g.members) == 0 && blocked[g.id] == "" {
					blocked[g.id] = "空组没有可替换成员"
				}
			}
		}
	}
	query := ""
	for current() {
		var rows []memberChoice
		if mode == removeGroupMember {
			rows = filterMemberships(all, query)
		} else {
			rows = filterMembers(all, query, nil, false)
		}
		items := []menuItem{{title: fmt.Sprintf("%s · F3 第 %d 条 · %s", action, target.ordinal, l.label()), disabled: true}, {title: fmt.Sprintf("搜索线路组…（%d/%d）", len(rows), len(all)), disabled: len(all) == 0}, {title: "清除搜索", disabled: query == ""}, {}}
		start := len(items)
		for _, r := range rows {
			title := fmt.Sprintf("%d. %s", r.ordinal, r.label)
			why := blocked[r.id]
			if why != "" {
				title += " · " + why
			}
			items = append(items, menuItem{title: title, disabled: why != ""})
		}
		if len(rows) == 0 {
			hint := "没有匹配的线路组"
			if len(all) == 0 {
				hint = "请先用 F5 新建线路组"
				if mode == fixGroupOutlet || mode == removeGroupMember {
					hint = "此线路还不是任何组的直接成员"
				}
			}
			items = append(items, menuItem{title: hint, disabled: true})
		}
		i := menu(items)
		if !current() || i < 0 || i >= len(items) || items[i].disabled || items[i].title == "" {
			return
		}
		if i == 1 {
			query = search(query)
			continue
		}
		if i == 2 {
			query = ""
			continue
		}
		r := rows[i-start]
		g := c.groups[r.ordinal-1]
		if mode == replaceGroupMember {
			edit, ok := chooseReplacementSlot(c, g, r.ordinal, target, menu, searchMember, confirm)
			if !ok {
				continue
			}
			if current() {
				save(edit)
			}
			return
		}
		var edit catalogEdit
		var body string
		ok := true
		switch mode {
		case fixGroupOutlet:
			edit, body, ok = c.fixedOutletDraft(target, r)
		case removeGroupMember:
			edit, body, ok = c.lineRemovalDraft(target, r)
		case appendGroupMember:
			edit = catalogEdit{op: "addMember", id: g.id, lineID: l.id}
			body = c.batchAppendReview(g, r.ordinal, []memberChoice{target}, []string{l.id})
		default:
			return
		}
		if !ok {
			return
		}
		if !confirm(body) {
			continue
		}
		if current() {
			save(edit)
		}
		return
	}
}

// Keep the selected IDs and their original F3 numbers together through the
// searchable outlet form. Nothing is written until the final review.
func createLineGroup(c catalog, scope []memberChoice, menu func([]menuItem) int, search func(string) string, form func(uintptr, string, string, []formField, string) bool, confirm func(string) bool, save func(catalogEdit) error, report func(error)) {
	phase, sample, dir := tray.phase, previewOnly(), tray.options.dir
	current := func() bool {
		return tray.options.dir == dir && tray.canStart() && tray.phase == phase && !tray.quitting && sample == previewOnly() && tray.catalog.revision == c.revision
	}
	if !current() {
		return
	}
	opts := scopeGroupOptions(c.memberChoices(groupRow{}), scope)
	ids := chooseGroupMembers(opts, func(items []menuItem) int {
		if !current() {
			return -1
		}
		i := menu(items)
		if !current() {
			return -1
		}
		return i
	}, search)
	if len(ids) == 0 || !current() {
		return
	}
	labels := make([]string, 0, len(ids)+1)
	var lineNumbers []int
	allowAuto := true
	for _, r := range opts.available {
		if len(labels) < len(ids) && r.id == ids[len(labels)] {
			allowAuto = allowAuto && !opts.fixedOnly[r.id]
			lineNumbers = append(lineNumbers, r.ordinal)
			labels = append(labels, fmt.Sprintf("F3 第 %d 条 · %s", r.ordinal, r.label))
		}
	}
	hint := fmt.Sprintf("按 F3 原顺序加入 %d 项。", len(ids))
	if allowAuto {
		lineNumbers = append(lineNumbers, 0)
		labels = append(labels, "自动选择（不指定固定出口）")
		hint += "可搜索“自动选择”。保存不启动测速或切换场景。"
	} else {
		hint += "所选成员含直连，只能使用固定出口。保存不切换场景。"
	}
	scenes := c.localGroupTargets()
	targets := []string{"仅建组，不修改场景"}
	sceneNumbers := []int{0}
	for _, r := range scenes {
		sceneNumbers = append(sceneNumbers, r.ordinal)
		targets = append(targets, fmt.Sprintf("F2 第 %d 项 · %s", r.ordinal, r.label))
	}
	fields := []formField{{Label: "组名称"}, {Label: "搜索出口或模式（F3 编号如 #3）", FilterNext: true}, {Label: "出口选择", Choices: labels, ordinals: lineNumbers}, {Label: "搜索场景（F2 编号如 #3、名称或原出口）", FilterNext: true}, {Label: "设为场景默认出口（可选）", Choices: targets, ordinals: sceneNumbers}}
	for current() && form(tray.hwnd, "多选线路新建组", hint, fields, "核对") {
		i := fields[2].Selected
		if !current() || i < 0 || i >= len(labels) {
			return
		}
		if strings.TrimSpace(fields[0].Value) == "" {
			report(errors.New("请填写线路组名称"))
			continue
		}
		draft := catalogEdit{op: "groupFromLines", name: fields[0].Value, memberIDs: ids, automaticGroup: i == len(ids)}
		note := "自动选择 · 使用默认测速地址和间隔，保存不启动测速。"
		if !draft.automaticGroup {
			draft.lineID = ids[i]
			note = "固定出口 · " + labels[i]
		}
		target := fields[4].Selected
		if target < 0 || target >= len(targets) {
			return
		}
		header := fmt.Sprintf("新建线路组“%s” · %d 项\n%s\n", safeLabel(draft.name), len(ids), note)
		body := memberReviewList(header, opts.available, ids)
		if target == 0 {
			body += "\n\n仅建组，不修改场景。确认创建？"
		} else {
			sc := c.scene(scenes[target-1].id)
			draft.targetSceneID = sc.id
			draft.previousLineID = sc.defaultID
			preview, ok := c.vpnPreview(catalogEdit{op: "newGroupOutlet", id: sc.id, previousLineID: sc.defaultID})
			if !ok {
				return
			}
			body += fmt.Sprintf("\n\n%s\n新默认出口 · %s\n保留规则映射及自动场景设置。\n%s", targets[target], safeLabel(draft.name), preview)
		}
		if !confirm(body) {
			continue
		}
		if !current() {
			return
		}
		err := save(draft)
		if err == nil {
			return
		}
		report(err)
		if err == errChanged {
			reloadCatalog()
			return
		}
		if err != errGroupCopyName {
			return
		}
	}
}

func appendLinesToGroup(c catalog, scope []memberChoice, menu func([]menuItem) int, searchLine, searchGroup func(string) string, confirm func(string) bool, save func(catalogEdit)) {
	phase, sample, dir := tray.phase, previewOnly(), tray.options.dir
	current := func() bool {
		return tray.options.dir == dir && tray.canStart() && !tray.quitting && tray.phase == phase && sample == previewOnly() && c.revision == tray.catalog.revision
	}
	pickCurrent := func(items []menuItem) int {
		if current() {
			if i := menu(items); current() {
				return i
			}
		}
		return -1
	}
	opts := scopeGroupOptions(c.memberChoices(groupRow{}), scope)
	opts.createGroup = false
	opts.appendGroup = true
	var destination string
	query := ""
	ids := reviewGroupMembers(opts, pickCurrent, searchLine, func(ids []string) bool {
		_, blocked := c.batchDestinations(ids)
		all := c.groupBrowserRows()
		for current() {
			rows := c.filterGroups(all, query)
			items := []menuItem{{title: fmt.Sprintf("追加 %d 项 · 选择已有线路组", len(ids)), disabled: true}, {title: "搜索目标组…"}, {title: "清除搜索", disabled: query == ""}, {title: "返回已选线路"}}
			start := len(items)
			for _, row := range rows {
				title := fmt.Sprintf("F5 第 %d 组 · %s", row.ordinal, row.label)
				why := blocked[row.id]
				if why != "" {
					title += " · " + why
				}
				items = append(items, menuItem{title: title, disabled: why != ""})
			}
			if len(rows) == 0 {
				items = append(items, menuItem{title: "没有匹配的线路组", disabled: true})
			}
			i := pickCurrent(items)
			if i < 0 || i >= len(items) || items[i].disabled || i == 3 {
				return false
			}
			if i == 1 {
				query = searchGroup(query)
				continue
			}
			if i == 2 {
				query = ""
				continue
			}
			row := rows[i-start]
			g := c.groups[row.ordinal-1]
			if !confirm(c.batchAppendReview(g, row.ordinal, opts.available, ids)) {
				return false
			}
			destination = g.id
			return current()
		}
		return false
	})
	if len(ids) > 0 && destination != "" && current() {
		save(catalogEdit{op: "addMembers", id: destination, memberIDs: ids})
	}
}
