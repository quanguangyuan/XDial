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
	items := []menuItem{{title: hint, disabled: true}, {}}
	if groups {
		for i, g := range c.groups {
			mode := c.line(g.selected).name
			if g.automatic {
				mode = "自动选择"
			} else if mode == "" {
				mode = "待添加成员"
			}
			if g.followed {
				mode += " · 订阅"
			}
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s · %d 项 · %s", i+1, c.line(g.id).name, len(g.members), mode)})
		}
		items = append(items, menuItem{title: "新建线路组…", disabled: !tray.canStart()})
		if previewOnly() {
			items = append(items, menuItem{title: "模拟测速任务（离线）…"})
		}
		i := pick(items) - 2
		if i == len(c.groups)+1 && previewOnly() {
			latencyDemoMenu(pick, memberSearch)
		} else if i == len(c.groups) {
			groupName(lineRow{})
		} else if i >= 0 && i < len(c.groups) {
			groupMenu(c, c.groups[i])
		}
		return
	}
	for i, s := range c.scenes {
		items = append(items, menuItem{title: fmt.Sprintf("%d. %s · %s", i+1, s.name, c.summary(s)), checked: c.active == s.id})
	}
	if len(c.scenes) == 0 {
		items = append(items, menuItem{title: "请先用 F2 新建场景", disabled: true})
	}
	if i := pick(items) - 2; i >= 0 {
		mappingMenu(c, c.scenes[i])
	}
}
func groupName(l lineRow) {
	fields := []formField{{Label: "组名称", Value: l.name}}
	if editForm(tray.hwnd, "线路组设置", "用 F5 添加成员和选择出口。VPN 和 Tailscale 请直接绑定到场景。", fields) {
		changeOnce(catalogEdit{op: "group", id: l.id, name: fields[0].Value})
	}
}
func groupMenu(c catalog, g groupRow) {
	locked := !tray.canStart()
	fixed := locked || g.followed
	title := c.line(g.id).name + " · 未测速"
	if g.followed {
		title += " · 订阅成员只读"
	}
	all := make([]memberChoice, 0, len(g.members))
	for n, id := range g.members {
		all = append(all, memberChoice{id, c.line(id).label(), n + 1})
	}
	query := ""
	for {
		visible := filterMembers(all, query, nil, false)
		items := []menuItem{
			{title: title, disabled: true},
			{title: "自动选择", checked: g.automatic, disabled: locked || len(g.members) == 0},
			{title: fmt.Sprintf("搜索成员…（%d/%d）", len(visible), len(all))},
			{title: "添加线路或组…", disabled: fixed},
			{title: "重命名…", disabled: fixed},
			{title: "删除线路组…", disabled: fixed || g.referenced},
			{title: "测速参数…", disabled: locked},
			{title: "整组测速范围（仅预览）…"},
			{title: "当前列表测速范围（仅预览）…"},
			{title: "本组单条出口预览…"}, {},
		}
		start := len(items)
		for _, v := range visible {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", v.ordinal, v.label), checked: !g.automatic && g.selected == v.id})
		}
		i := pick(items)
		e := catalogEdit{id: g.id, op: "chooseMember"}
		switch i {
		case 1:
		case 2:
			query = memberSearch(query)
			continue
		case 3:
			addGroupMembers(c, g)
			return
		case 4:
			groupName(c.line(g.id))
			return
		case 5:
			if !message("删除线路组", "删除“"+c.line(g.id).name+"”？成员线路将保留。", 0x134) {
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
		default:
			if i < start {
				return
			}
			v := visible[i-start]
			j := v.ordinal - 1
			e.lineID = v.id
			action := pick(groupMemberActions(locked, g.followed, c.line(e.lineID).enabled, j, len(g.members)))
			if action == 4 {
				message("成员单条出口预览", c.latencyExit(v.id).description(), 0x40)
				continue
			}
			if action < 0 {
				return
			}
			e.op = []string{"chooseMember", "memberUp", "memberDown", "removeMember"}[action]
			if action == 3 && !message("移除成员", "从组中移除“"+c.line(e.lineID).name+"”？原线路将保留。", 0x134) {
				return
			}
		}
		changeOnce(e)
		return
	}
}

func memberSearch(query string) string {
	fields := []formField{{Label: "名称、协议或来源", Value: query}}
	if actionForm(tray.hwnd, "搜索线路或组", "用空格分隔多个关键词，留空显示全部。", fields, "搜索") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

func addGroupMembers(c catalog, g groupRow) {
	choices := c.memberChoices(g)
	if len(choices) == 0 {
		message("暂无可用成员", "可添加已启用的代理线路或非空子组。VPN 和 Tailscale 请直接绑定到场景。", 0x40)
		return
	}
	ids := chooseGroupMembers(choices, pick, memberSearch)
	if len(ids) > 0 {
		if c.revision != tray.catalog.revision {
			showError(errChanged)
			return
		}
		changeOnce(catalogEdit{op: "addMembers", id: g.id, memberIDs: ids})
	}
}

func chooseGroupMembers(all []memberChoice, menu func([]menuItem) int, search func(string) string) []string {
	chosen := map[string]bool{}
	query := ""
	selectedOnly := false
	for {
		rows := filterMembers(all, query, chosen, selectedOnly)
		items := []menuItem{
			{title: fmt.Sprintf("确认添加 %d 项", len(chosen)), disabled: len(chosen) == 0},
			{title: fmt.Sprintf("搜索…（显示 %d/%d）", len(rows), len(all))},
			{title: "仅看已选", checked: selectedOnly},
			{title: "全选当前结果", disabled: len(rows) == 0 || selectedOnly},
			{title: "清空全部选择", disabled: len(chosen) == 0},
			{title: "取消"}, {},
		}
		start := len(items)
		for _, v := range rows {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", v.ordinal, v.label), checked: chosen[v.id]})
		}
		i := menu(items)
		switch i {
		case 0:
			return chosenMembers(all, chosen)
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
	m := c.mappings[sc.id]
	locked := m.remote || !tray.canStart()
	fixed := locked || m.interleaved
	title := sc.name + " · 默认 " + c.line(sc.defaultID).name
	if locked {
		title += " · 只读"
	} else if m.interleaved {
		title += " · 交错匹配，仅可换出口"
	}
	items := []menuItem{{title: title, disabled: true}}
	labels := map[string]string{}
	used := map[string]bool{}
	for _, r := range c.rules {
		labels[r.id] = r.label
	}
	for i, b := range m.bindings {
		desc := labels[b.rule]
		used[b.rule] = true
		if b.conditions > 0 {
			desc += fmt.Sprintf(" · %d 个条件", b.conditions)
		}
		items = append(items, menuItem{title: fmt.Sprintf("%d. %s → %s", i+1, desc, c.line(b.line).label()), disabled: locked})
	}
	items = append(items, menuItem{}, menuItem{title: "添加规则映射…", disabled: fixed})
	i := pick(items) - 1
	if i < 0 {
		return
	}
	e := catalogEdit{id: sc.id, index: i, op: "addBinding"}
	if i < len(m.bindings) {
		b := m.bindings[i]
		e.ruleID = b.rule
		e.lineID = b.line
		a := pick([]menuItem{{title: "更换出口…"}, {title: "上移", disabled: fixed || i == 0}, {title: "下移", disabled: fixed || i == len(m.bindings)-1}, {title: "移除映射…", disabled: fixed}})
		if a < 0 {
			return
		}
		e.op = []string{"setBinding", "bindingUp", "bindingDown", "removeBinding"}[a]
		if a != 0 {
			if message("修改映射", "更改“"+sc.name+"”的映射可能改变下次单目标拨号使用的 VPN。确认"+[]string{"", "上移", "下移", "移除"}[a]+"“"+labels[b.rule]+"”？", 0x134) {
				changeOnce(e)
			}
			return
		}
	} else {
		var choices []menuItem
		var ids []string
		for n, r := range c.rules {
			if r.enabled && !used[r.id] {
				choices = append(choices, menuItem{title: fmt.Sprintf("%d. %s", n+1, r.label)})
				ids = append(ids, r.id)
			}
		}
		if len(ids) == 0 {
			message("暂无可用规则", "请按 F8 新建并启用手动规则，或导入包含规则的配置。", 0x40)
			return
		}
		j := pick(choices)
		if j < 0 {
			return
		}
		e.ruleID = ids[j]
	}
	var choices, ids []string
	selected := -1
	for n, l := range c.lines {
		if !l.enabled || l.emptyGroup {
			continue
		}
		if l.id == e.lineID {
			selected = len(ids)
		}
		choices = append(choices, fmt.Sprintf("%d. %s", n+1, l.label()))
		ids = append(ids, l.id)
	}
	if len(ids) == 0 {
		return
	}
	fields := []formField{{Label: "规则", Value: labels[e.ruleID], ReadOnly: true}, {Label: "出口", Choices: choices, Selected: selected}}
	if editForm(tray.hwnd, "场景规则映射 · "+sc.name, "普通拨盘仅走 VPN。托盘菜单可按 IPv4 网段连接，直连将被阻断。", fields) {
		j := fields[1].Selected
		if j < 0 || j >= len(ids) {
			message("未保存", "请先选择出口。", 0x30)
			return
		}
		e.lineID = ids[j]
		changeOnce(e)
	}
}

func showScenarioPlan() {
	if tray.menu || formDraft != nil {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	c := tray.catalog
	if len(c.scenes) == 0 {
		message("分流预览", "请先用 F2 新建场景。", 0x40)
		return
	}
	var items []menuItem
	for i, s := range c.scenes {
		items = append(items, menuItem{title: fmt.Sprintf("%d. %s · %s", i+1, s.name, c.summary(s)), checked: c.active == s.id})
	}
	count := len(items)
	items = append(items, menuItem{}, menuItem{title: "域名与 IP 对比（仅离线）…"})
	i := pick(items)
	compare := i == count+1
	if compare {
		i = pick(items[:count])
	}
	if i < 0 || i >= count {
		return
	}
	lib, err := currentLibrary()
	if err != nil {
		showError(err)
		return
	}
	if compare {
		fields := []formField{{Label: "测试域名 A", Value: "app.example.invalid"}, {Label: "测试私网 IPv4 地址", Value: "10.1.2.3"}, {Label: "同一 IP 的域名 B（可选）"}}
		if tray.options.target.IsValid() {
			fields[1].Value = tray.options.target.Addr().String()
		}
		for actionForm(tray.hwnd, "域名与 IP 对比", "仅内存计算，不解析域名，不保存输入，不改变连接。", fields, "对比") {
			body, e := c.compareDomain(lib, c.scenes[i].id, fields[0].Value, fields[1].Value, fields[2].Value)
			if e != nil {
				showError(e)
				if e == errCompareInput {
					continue
				}
				return
			}
			message("离线对比 · 未应用", body, 0x40)
			return
		}
		return
	}
	body, err := c.scenarioPlan(lib, c.scenes[i].id, tray.options.target)
	if err != nil {
		showError(err)
		return
	}
	message("分流预览 · 离线计算", body, 0x40)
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
		{title: "设为固定出口", disabled: locked || !enabled},
		{title: "上移", disabled: fixed || index == 0},
		{title: "下移", disabled: fixed || index == count-1},
		{title: "从组中移除…", disabled: fixed},
		{title: "单条出口预览…"},
	}
}
