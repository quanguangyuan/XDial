package main

import (
	"fmt"
	"strings"
)

func mappingSearch(query string) string {
	fields := []formField{{Label: "规则、线路、协议或来源", Value: query}}
	if actionForm(tray.hwnd, "搜索已有映射", "用空格分隔关键词。编号和移动位置始终按完整列表计算。", fields, "搜索") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

// Return the original binding index, or len(all) plus 0 for add, 1 for batch replacement, 2 for batch removal, 3 for batch add.
func chooseMapping(c catalog, all []memberChoice, title string, locked, fixed bool, menu func([]menuItem) int, search func(string) string) int {
	query := ""
	for tray.catalog.revision == c.revision {
		rows := filterMembers(all, query, nil, false)
		items := []menuItem{
			{title: title, disabled: true},
			{title: fmt.Sprintf("搜索已有映射…（%d/%d）", len(rows), len(all)), disabled: len(all) == 0},
			{title: "清除搜索", disabled: query == ""},
			{title: "添加规则映射…", disabled: fixed},
			{title: "批量更换出口…", disabled: locked || len(all) < 2},
			{title: "批量移除映射…", disabled: locked || fixed || len(all) < 2},
			{title: "批量添加映射…", disabled: locked || fixed || len(c.rules) == 0},
		}
		start := len(items)
		for _, r := range rows {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", r.ordinal, r.label), disabled: locked})
		}
		if len(rows) == 0 {
			empty := "没有匹配的映射"
			if len(all) == 0 {
				empty = "此场景暂无规则映射"
			}
			items = append(items, menuItem{title: empty, disabled: true})
		}
		i := menu(items)
		if i < 0 || i >= len(items) || items[i].disabled || items[i].title == "" || tray.catalog.revision != c.revision {
			break
		}
		switch i {
		case 1:
			query = search(query)
		case 2:
			query = ""
		case 3, 4, 5, 6:
			if tray.canStart() && !tray.quitting {
				return len(all) + i - 3
			}
			return -1
		default:
			if tray.canStart() {
				return rows[i-start].ordinal - 1
			}
			return -1
		}
	}
	return -1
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
		text += fmt.Sprintf("与完整列表第 %d 条交换顺序？\n%s", j+1, all[j].label)
	}
	return text + "\n\n修改可能改变规则优先级和下次单目标拨号使用的 VPN。"
}

func chooseMappingMove(c catalog, sc sceneRow, all []memberChoice, from int, menu func([]menuItem) int, search func(string) string, confirm func(string) bool) (catalogEdit, bool) {
	m := c.mappings[sc.id]
	if m.remote || m.interleaved || len(all) != len(m.bindings) || len(all) < 2 || from < 0 || from >= len(all) {
		return catalogEdit{}, false
	}
	sample := previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.catalog.revision == c.revision && sample == previewOnly()
	}
	query := ""
	for current() {
		rows := filterMembers(all, query, nil, false)
		items := []menuItem{
			{title: fmt.Sprintf("第 %d 条 · %s · 选择移动后的编号", from+1, all[from].label), disabled: true},
			{title: fmt.Sprintf("搜索目标位置…（%d/%d）", len(rows), len(all))},
			{title: "清除搜索", disabled: query == ""},
		}
		start := len(items)
		for _, r := range rows {
			items = append(items, menuItem{title: fmt.Sprintf("第 %d 条 · 当前为 %s", r.ordinal, r.label), disabled: r.ordinal == from+1})
		}
		if len(rows) == 0 {
			items = append(items, menuItem{title: "没有匹配的映射", disabled: true})
		}
		i := menu(items)
		if !current() || i < 0 || i >= len(items) || items[i].disabled {
			break
		}
		switch i {
		case 1:
			query = search(query)
			continue
		case 2:
			query = ""
			continue
		}
		to := rows[i-start].ordinal - 1
		side := "之前"
		if to > from {
			side = "之后"
		}
		body := fmt.Sprintf("场景“%s” · 完整列表第 %d 条 → 第 %d 条\n%s\n\n移到原第 %d 条%s？\n%s\n\n其他映射相对顺序不变。仅保存配置，可能改变规则优先级和下次单目标拨号使用的 VPN。", c.sceneLabel(sc), from+1, to+1, all[from].label, to+1, side, all[to].label)
		if !confirm(body) {
			continue
		}
		if !current() {
			break
		}
		target := func(j int) bindingTarget { b := m.bindings[j]; return bindingTarget{j, b.rule, b.line} }
		return catalogEdit{op: "moveBinding", id: sc.id, bindingTargets: []bindingTarget{target(from), target(to)}}, true
	}
	return catalogEdit{}, false
}
