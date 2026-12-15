package main

import (
	"fmt"
	"strings"
)

func routingMenu(groups bool) {
	if tray.menu || formDraft != nil {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false; refreshTray() }()
	c := tray.catalog
	hint := "仅保存配置 · 按网段连接仅支持普通 IPv4 网段，不测速"
	if !tray.canStart() {
		hint = "连接期间只读 · 按网段连接仅支持普通 IPv4 网段，不测速"
	} else if previewOnly() {
		hint = "临时示例 · 退出即丢弃，不执行分流或测速"
	}
	if groups {
		choice := chooseGroup(c, hint, pick, groupBrowserSearch)
		switch choice.op {
		case "groupIntervals":
			editGroupIntervals(c, choice.rows, pick, groupSearch, actionForm, message, changeOnce)
		case "automaticGroups":
			restoreAutomaticGroups(c, choice.rows, pick, groupSearch, message, changeOnce)
		case "demo":
			latencyDemoMenu(pick, memberSearch)
		case "new":
			groupName(lineRow{})
		case "open":
			openLineUse(c, lineUse{kind: "group", owner: choice.group.id, index: -1})
		}
		return
	}
	if choice := chooseRoutingScene(c, hint, false, pick, sceneFilterSearch); choice.op == "mapping" {
		mappingMenu(c, choice.scene)
	}
}
func groupName(l lineRow) {
	fields := []formField{{Label: "组名称", Value: l.name}}
	if editForm(tray.hwnd, "线路组设置", "用 F5 添加成员和选择出口。VPN 和 Tailscale 请直接绑定到场景。", fields) {
		changeOnce(catalogEdit{op: "group", id: l.id, name: fields[0].Value})
	}
}
func groupMenu(c catalog, g groupRow, focus int) lineUse {
	return browseGroup(c, g, focus, pick, func(body string) bool { return message("保存前核对 · 线路组", body, 0x134) }, changeOnce)
}

func browseGroup(c catalog, g groupRow, focus int, pick func([]menuItem) int, confirmOutlet func(string) bool, save func(catalogEdit)) (next lineUse) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && phase == tray.phase && sample == previewOnly() && c.revision == tray.catalog.revision
	}
	locked := !tray.canStart()
	fixed := locked || g.followed
	choices := c.memberChoices(g)
	autoTitle := "自动选择…"
	if choices.containsDirect {
		autoTitle += " · 组内含直连，无法启用"
	}
	target, canBind := c.groupOutletChoice(g.id)
	title := groupTitle(c.line(g.id)) + " · 未测速"
	if g.followed {
		title += " · 订阅成员只读"
	}
	all := make([]memberChoice, 0, len(g.members))
	for n, id := range g.members {
		label := c.line(id).label()
		if n == focus {
			label = "【引用】" + label
		}
		all = append(all, memberChoice{id, label, n + 1})
	}
	query := ""
	for current() {
		visible := filterNumberedRows(all, query, nil, false)
		items := []menuItem{
			{title: title, disabled: true},
			{title: autoTitle, checked: g.automatic, disabled: locked || g.automatic || len(g.members) == 0 || choices.containsDirect},
			{title: fmt.Sprintf("搜索成员…（%d/%d）", len(visible), len(all))},
			{title: fmt.Sprintf("添加线路或组…（可选 %d 项）", len(choices.available)), disabled: fixed || len(choices.available)+len(choices.blocked) == 0},
			{title: "重命名…", disabled: fixed},
			{title: "删除线路组…", disabled: fixed || g.referenced},
			{title: "测速参数…", disabled: locked},
			{title: "整组测速范围（仅预览）…"},
			{title: "当前列表测速范围（仅预览）…"},
			{title: "本组单条出口预览…"},
			{title: fmt.Sprintf("查看引用（%d）…", len(c.lineUses[g.id]))},
			{title: "批量移除成员…", disabled: fixed || len(all) == 0 || (g.referenced && len(all) == 1)},
			{title: "复制线路组…", disabled: fixed},
			{title: "复制成员到其他组…", disabled: locked || len(all) == 0 || len(c.groups) < 2},
			{title: "选取成员另存为新组…", disabled: fixed || len(all) == 0},
			{title: "设为场景默认出口…", disabled: locked || !canBind},
			{title: "查看全部关联场景…"},
			{title: "移动成员到其他组…", disabled: fixed || len(all) == 0 || len(c.groups) < 2 || len(all) == 1 && g.referenced},
			{title: "批量调整成员顺序…", disabled: fixed || len(all) < 2}, {},
		}
		start := len(items)
		for _, v := range visible {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", v.ordinal, v.label), checked: !g.automatic && g.selected == v.id})
		}
		i := pick(items)
		if !current() || i < 0 || i >= len(items) || items[i].disabled || items[i].title == "" {
			return
		}
		e := catalogEdit{id: g.id, op: "chooseMember"}
		switch i {
		case 1:
		case 2:
			query = numberedMemberSearch(query)
			continue
		case 4:
			groupName(c.line(g.id))
			return
		case 5:
			if !message("删除线路组", "删除“"+groupTitle(c.line(g.id))+"”？成员线路将保留。", 0x134) {
				return
			}
			e.op = "removeGroup"
		case 6:
			editGroupTiming(c, g)
			return
		case 7:
			showLatencyScope("整组", c.latencyScope(all))
			continue
		case 8:
			showLatencyScope("当前列表", c.latencyScope(visible))
			continue
		case 9:
			message("本组单条出口预览", c.latencyExit(g.id).description(), 0x40)
			continue
		case 15:
			setSceneOutlet(c, target, pick, sceneFilterSearch, confirmOutlet, save)
			return
		case 14:
			showGroupSelection(c, g, pick, memberSearch, func(body string) bool { return message("核对新组成员", body, 0x134) }, actionForm, applyChange, showError)
			return
		case 18:
			edit, ok := chooseMemberReorder(c, g, all, pick, numberedMemberSearch, confirmOutlet)
			if !ok {
				return
			}
			e = edit
		case 13, 17:
			copyEdit, ok := chooseMemberTransfer(c, g, i == 17, pick, groupSearch, memberSearch, confirmOutlet)
			if !ok {
				return
			}
			e = copyEdit
		case 12:
			showGroupCopy(c, g, actionForm, applyChange, showError)
			return
		case 3, 11:
			pickCurrent := func(items []menuItem) int {
				if current() {
					if i := pick(items); current() {
						return i
					}
				}
				return -1
			}
			var ids []string
			if i == 3 {
				number := 0
				for n, group := range c.groups {
					if group.id == g.id {
						number = n + 1
						break
					}
				}
				if number == 0 {
					return
				}
				ids = reviewGroupMembers(choices, pickCurrent, memberSearch, func(ids []string) bool {
					return confirmOutlet(c.batchAppendReview(g, number, choices.available, ids))
				})
				e.op = "addMembers"
			} else {
				ids = reviewGroupMembers(removalChoices(g, all), pickCurrent, memberSearch, func(ids []string) bool {
					return confirmOutlet(c.removalConfirmation(g, all, ids))
				})
				e.op = "removeMembers"
			}
			if len(ids) == 0 {
				continue
			}
			e.memberIDs = ids
		case 10, 16:
			var use lineUse
			if i == 16 {
				use = browseReferences(c, groupTitle(c.line(g.id))+" · 已保存的关联场景（含父组）", "暂无关联场景", c.groupSceneUses(g.id), pick, referenceSearch)
			} else {
				use = chooseLineUse(c, c.line(g.id), pick)
			}
			if !current() {
				return
			}
			if use.kind != "" {
				return use
			}
			continue
		default:
			if i < start {
				return
			}
			v := visible[i-start]
			j := v.ordinal - 1
			e.lineID = v.id
			canFix := c.line(v.id).canStartScene() && (g.automatic || v.id != g.selected)
			actions := groupMemberActions(locked, g.followed, canFix, j, len(g.members))
			if why := g.removalBlock(v.id); !fixed && why != "" {
				actions[3] = menuItem{title: "移除受限 · " + why, disabled: true}
			}
			if len(choices.available) == 0 && !fixed {
				actions[6] = menuItem{title: "替换成员 · 暂无可用线路或组", disabled: true}
			}
			action := pick(actions)
			if !current() || action < 0 || action >= len(actions) || actions[action].disabled {
				return
			}
			if action == 4 {
				message("成员单条出口预览", c.latencyExit(v.id).description(), 0x40)
				continue
			}
			if action == 6 {
				replacement, ok := chooseReplacement(c, g, j, choices.available, pick, memberSearch, confirmOutlet)
				if !ok {
					return
				}
				e = replacement
				break
			}
			if action == 5 {
				move, ok := chooseMemberMove(c, g, all, j, pick, numberedMemberSearch, func(body string) bool { return message("移动组成员", body, 0x134) })
				if !ok {
					return
				}
				e = move
				break
			}
			e.op = []string{"chooseMember", "memberUp", "memberDown", "removeMember"}[action]
			if action == 3 && !confirmOutlet(c.removalConfirmation(g, all, []string{e.lineID})) {
				return
			}
		}
		if !current() || !tray.canStart() {
			return
		}
		if e.op == "chooseMember" {
			edit, body, ok := c.groupOutletDraft(e.id, e.lineID)
			if !ok || !confirmOutlet(body) || !current() || !tray.canStart() {
				return
			}
			e = edit
		}
		save(e)
		return
	}
	return
}

func memberSearch(query string) string {
	fields := []formField{{Label: "名称、协议或来源", Value: query}}
	if actionForm(tray.hwnd, "搜索线路或组", "用空格分隔多个关键词，留空显示全部。", fields, "搜索") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

func chooseGroupMembers(options memberOptions, menu func([]menuItem) int, search func(string) string) []string {
	return reviewGroupMembers(options, menu, search, nil)
}

func reviewGroupMembers(options memberOptions, menu func([]menuItem) int, search func(string) string, confirmSelection func([]string) bool) []string {
	return reviewBatch(options, menu, search, confirmSelection, "")
}

func reviewBatch(options memberOptions, menu func([]menuItem) int, search func(string) string, confirmSelection func([]string) bool, ruleScene string) []string {
	all := options.available
	showBlocked := options.removal || len(all) == 0
	verb := "添加"
	if options.copyTo != "" {
		verb = "复制"
	}
	if options.transfer {
		verb = "移动"
	}
	if options.removal {
		verb = "移除"
	}
	chosen := map[string]bool{}
	query := ""
	selectedOnly := false
	filter := filterMembers
	if options.replacement != "" && !options.removal {
		verb = "更换"
	}
	if options.automaticGroups {
		verb = "恢复"
	}
	if options.intervalLabel != "" {
		verb = "设置"
	}
	if options.createGroup || options.appendGroup || options.intervalLabel != "" || options.automaticGroups || options.replacement != "" {
		filter = filterNumberedRows
	}
	if options.reorderFilter != nil {
		filter = options.reorderFilter
	} else if options.sceneFilter != nil {
		filter = options.sceneFilter
	}
	for {
		rows := filter(all, query, chosen, selectedOnly)
		var blocked []memberChoice
		if showBlocked && !selectedOnly {
			blocked = filter(options.blocked, query, nil, false)
		}
		confirm := fmt.Sprintf("确认%s %d 项", verb, len(chosen))
		if options.copyTo != "" {
			confirm = fmt.Sprintf("预览复制 %d 项到 %s…", len(chosen), options.copyTo)
		}
		if options.transfer {
			confirm = fmt.Sprintf("预览移动 %d 项到 %s…", len(chosen), options.copyTo)
		}
		if options.reorderTotal > 0 {
			confirm = fmt.Sprintf("为 %d 项选择插入位置…", len(chosen))
			if len(all) < options.reorderTotal {
				confirm += fmt.Sprintf(" · 可移动 %d/%d 项", len(all), options.reorderTotal)
			}
			if len(chosen) == options.reorderTotal {
				confirm = "请至少留一项作为位置参照"
			}
		}
		if options.appendGroup {
			confirm = fmt.Sprintf("为 %d 项选择已有线路组…", len(chosen))
		}
		if options.createGroup {
			confirm = fmt.Sprintf("用 %d 项新建线路组…", len(chosen))
		}
		empty := "没有匹配的成员"
		if options.reorderTotal > 0 {
			empty = "没有匹配的项目"
		}
		if ruleScene != "" {
			confirm = fmt.Sprintf("为 %d 条规则选择出口… · %s", len(chosen), ruleScene)
			if confirmSelection != nil {
				confirm = fmt.Sprintf("继续添加 %d 条映射… · %s", len(chosen), ruleScene)
			}
			empty = "没有匹配的规则"
		}
		if options.replacement != "" {
			confirm = fmt.Sprintf("预览 %d 条映射改用 %s…", len(chosen), options.replacement)
			empty = "没有匹配的引用"
			if options.fixGroups {
				confirm = fmt.Sprintf("预览 %d 个组固定使用 %s…", len(chosen), options.replacement)
				empty = "没有匹配的线路组"
			} else if options.removal {
				confirm = fmt.Sprintf("预览从 %d 个组移除 %s…", len(chosen), options.replacement)
				empty = "没有匹配的线路组"
			} else if options.groupReplacement {
				confirm = fmt.Sprintf("预览 %d 个组替换为 %s…", len(chosen), options.replacement)
				empty = "没有匹配的线路组"
			} else if options.reorderFilter != nil {
				filter = options.reorderFilter
			} else if options.sceneFilter != nil {
				confirm = fmt.Sprintf("预览 %d 个场景默认改用 %s…", len(chosen), options.replacement)
				empty = "没有匹配的场景"
			}
		}
		if options.automaticGroups {
			confirm = fmt.Sprintf("预览 %d 个组恢复自动选择…", len(chosen))
			empty = "没有匹配的线路组"
		}
		if options.intervalLabel != "" {
			confirm = fmt.Sprintf("预览 %d 个组的测速间隔改为 %s…", len(chosen), options.intervalLabel)
			empty = "没有匹配的线路组"
		}
		full := options.keepOne && len(chosen) == len(all)
		if full {
			confirm = "使用中的组至少保留一项"
		}
		items := []menuItem{
			{title: confirm, disabled: len(chosen) == 0 || full || options.reorderTotal > 0 && len(chosen) == options.reorderTotal},
			{title: fmt.Sprintf("搜索…（可选 %d/%d）", len(rows), len(all))},
			{title: "仅看已选", checked: selectedOnly},
			{title: "全选当前结果", disabled: len(rows) == 0 || selectedOnly},
			{title: "清空全部选择", disabled: len(chosen) == 0},
			{title: "取消"},
			{title: fmt.Sprintf("显示不可%s的原因（%d 项）", verb, len(options.blocked)), checked: showBlocked && !selectedOnly, disabled: selectedOnly || len(options.blocked) == 0},
		}
		start := len(items)
		for _, v := range rows {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", v.ordinal, v.label), checked: chosen[v.id]})
		}
		for _, v := range blocked {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", v.ordinal, v.label), disabled: true})
		}
		if len(rows)+len(blocked) == 0 {
			items = append(items, menuItem{title: empty, disabled: true})
		}
		i := menu(items)
		if i < 0 || i >= len(items) || items[i].disabled {
			return nil
		}
		switch i {
		case 6:
			showBlocked = !showBlocked
		case 0:
			ids := chosenMembers(all, chosen)
			if confirmSelection == nil || confirmSelection(ids) {
				return ids
			}
			selectedOnly = true
			query = ""
		case 1:
			query = search(query)
		case 2:
			selectedOnly = !selectedOnly
			query = ""
		case 3:
			for _, v := range rows {
				chosen[v.id] = true
			}
		case 4:
			clear(chosen)
			selectedOnly = false
		default:
			if i < start || i >= len(items) {
				return nil
			}
			id := rows[i-start].id
			if chosen[id] {
				delete(chosen, id)
			} else {
				chosen[id] = true
			}
		}
	}
}
func mappingMenu(c catalog, sc sceneRow) {
	openLineUse(c, lineUse{kind: "mapping", owner: sc.id, index: -1})
}

func mappingStep(c catalog, sc sceneRow, focus int) (next lineUse) {
	m := c.mappings[sc.id]
	locked := m.remote || !tray.canStart()
	fixed := locked || m.interleaved
	scene := c.sceneLabel(sc)
	title := scene + " · 默认出口 · " + c.line(sc.defaultID).label()
	if sc.subscriptionDefault {
		title = scene + " · 订阅默认出口（只读）"
	}
	if locked && !m.remote {
		title += " · 只读"
	} else if !locked && m.interleaved {
		title += " · 交错匹配，映射仅可换出口"
	}
	labels := map[string]string{}
	for _, r := range c.rules {
		labels[r.id] = r.label
	}
	all := c.mappingChoices(sc.id, labels)
	if focus >= 0 && focus < len(all) {
		all[focus].label = "【引用】" + all[focus].label
	}
	if locked {
		title += " · 选择映射查看规则或出口"
	}
	i, scope := chooseMappingScope(c, sc.id, all, title, locked, fixed, pick, mappingFilterSearch)
	if i < 0 {
		return
	}
	if i == len(all)+4 {
		return defaultOutletMenu(c, sc, pick, actionForm, message, changeOnce)
	}
	if locked {
		return inspectReadOnlyMapping(c, sc, i, pick, referenceSearch)
	}
	if i == len(all)+5 {
		if edit, ok := chooseMappingReorder(c, sc, all, scope, pick, mappingFilterSearch, func(body string) bool { return message("批量调整映射顺序", body, 0x134) }); ok {
			changeOnce(edit)
		}
		return
	}
	if i == len(all)+3 {
		editMappingBatch(c, sc, all, nil, true, pick, ruleSearch, actionForm, message, changeOnce)
		return
	}
	if i == len(all)+2 {
		targets := pickBindingBatch(c, sc, all, scope, pick, mappingFilterSearch, func(body string) bool { return message("批量移除映射", body, 0x134) })
		if len(targets) > 0 {
			changeOnce(catalogEdit{op: "removeBindings", id: sc.id, bindingTargets: targets})
		}
		return
	}
	if i == len(all)+1 {
		editMappingBatch(c, sc, all, scope, false, pick, mappingFilterSearch, actionForm, message, changeOnce)
		return
	}
	e := catalogEdit{id: sc.id, index: i, op: "addBinding"}
	if i < len(m.bindings) {
		b := m.bindings[i]
		e.ruleID = b.rule
		e.lineID = b.line
		phase, sample := tray.phase, previewOnly()
		a := pick([]menuItem{{title: "更换出口…"}, {title: "上移", disabled: fixed || i == 0}, {title: "下移", disabled: fixed || i == len(m.bindings)-1}, {title: "移除映射…", disabled: fixed}, {title: "移动到指定位置…", disabled: fixed || len(all) < 2}, {title: "规则详情与引用…"}, {title: "出口详情与引用…"}})
		if tray.quitting || c.revision != tray.catalog.revision || phase != tray.phase || sample != previewOnly() {
			return
		}
		if a == 6 {
			return inspectOutlet(c, sc, i, pick, referenceSearch)
		}
		if a == 5 {
			return inspectMapping(c, sc, i, pick, referenceSearch)
		}
		if a == 4 {
			if move, ok := chooseMappingMove(c, sc, all, i, pick, mappingFilterSearch, func(body string) bool { return message("移动映射", body, 0x134) }); ok {
				changeOnce(move)
			}
			return
		}
		if a < 0 || a > 3 {
			return
		}
		e.op = []string{"setBinding", "bindingUp", "bindingDown", "removeBinding"}[a]
		if a != 0 {
			confirmOutlet(c, e, mappingConfirmation(scene, all, i, a))
			return
		}
	} else {
		r, ok := chooseRule(c, sc.id, "添加规则映射 · "+scene, pick, ruleSearch)
		if !ok {
			return
		}
		e.ruleID = r.id
	}
	editSingleOutlet(c, e, all, labels[e.ruleID], actionForm, message, changeOnce)
	return
}

func showScenarioPlan() {
	if tray.menu || formDraft != nil {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	c := tray.catalog
	choice := chooseRoutingScene(c, "分流预览 · 只查看，不切换场景", true, pick, sceneFilterSearch)
	if choice.op == "" {
		return
	}
	scene := c.sceneLabel(choice.scene)
	lib, err := currentLibrary()
	if err != nil {
		showError(err)
		return
	}
	if choice.op == "compare" {
		fields := []formField{{Label: "测试域名 A", Value: "app.example.invalid"}, {Label: "测试私网 IPv4 地址", Value: "10.1.2.3"}, {Label: "同一 IP 的域名 B（可选）"}}
		if tray.options.target.IsValid() {
			fields[1].Value = tray.options.target.Addr().String()
		}
		for actionForm(tray.hwnd, "域名与 IP 对比 · "+scene, "仅内存计算，不解析域名，不保存输入，不改变连接。", fields, "对比") {
			body, e := c.compareDomain(lib, choice.scene.id, fields[0].Value, fields[1].Value, fields[2].Value)
			if e != nil {
				showError(e)
				if e == errCompareInput {
					continue
				}
				return
			}
			message("离线对比 · 未应用 · "+scene, body, 0x40)
			return
		}
		return
	}
	body, err := c.scenarioPlan(lib, choice.scene.id, tray.options.target)
	if err != nil {
		showError(err)
		return
	}
	message("分流预览 · 离线计算 · "+scene, body, 0x40)
}

func groupTimingFields(g groupRow) []formField {
	current := "默认地址"
	if g.customURL {
		current = "自定义地址（已隐藏）"
	}
	return []formField{
		{Label: "自动测速间隔（留空默认 3m，最长 30m）", Value: g.interval},
		{Label: "测速地址", Choices: []string{"保留" + current, "替换地址", "恢复默认地址"}},
		{Label: "新地址（仅替换时填写，请勿包含凭据）"},
	}
}

func editGroupTiming(c catalog, g groupRow) {
	hint := "仅保存设置，不启动测速。固定选线时保留参数，供自动选择使用。"
	if g.invalidInterval {
		hint = "原间隔无效，保存时留空将恢复默认值。保存不启动测速。"
	}
	fields := groupTimingFields(g)
	for editForm(tray.hwnd, "测速参数 · "+c.line(g.id).name, hint, fields) {
		if c.revision != tray.catalog.revision {
			showError(errChanged)
			return
		}
		timing := groupTiming{interval: fields[0].Value, action: fields[1].Selected, address: fields[2].Value}
		if err := timing.patch(editObject{}); err != nil {
			showError(err)
			continue
		}
		changeOnce(catalogEdit{op: "groupTiming", id: g.id, timing: timing})
		return
	}
}

func showLatencyScope(label string, s latencyScope) {
	items := []menuItem{{title: label + " · 离线预览，未发起测速", disabled: true}, {title: s.summary(), disabled: true}, {title: "返回"}, {}}
	if len(s.rows) == 0 {
		items = append(items, menuItem{title: "没有匹配的成员", disabled: true})
	}
	for _, row := range s.rows {
		items = append(items, menuItem{title: row, disabled: true})
	}
	pick(items)
}

func groupMemberActions(locked, followed, enabled bool, index, count int) []menuItem {
	fixed := locked || followed
	return []menuItem{
		{title: "设为固定出口…", disabled: locked || !enabled},
		{title: "上移", disabled: fixed || index == 0},
		{title: "下移", disabled: fixed || index == count-1},
		{title: "从组中移除…", disabled: fixed},
		{title: "单条出口预览…"},
		{title: "移动到指定位置…", disabled: fixed || count < 2},
		{title: "替换成员…", disabled: fixed},
	}
}
