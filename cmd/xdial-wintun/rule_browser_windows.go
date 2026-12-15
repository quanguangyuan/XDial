package main

import (
	"fmt"
	"strings"
)

func ruleSearch(query string) string {
	fields := []formField{{Label: "名称或来源", Value: query}}
	if actionForm(tray.hwnd, "搜索规则", "用空格分隔多个关键词，留空显示全部。不搜索规则内容或下载地址。", fields, "搜索") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

// F8 may return a new, empty rule. F6 always returns an enabled, unbound ID.
func chooseRule(c catalog, sceneID, hint string, menu func([]menuItem) int, search func(string) string) (ruleRow, bool) {
	mapping := sceneID != ""
	m := c.mappings[sceneID]
	current := func() bool {
		return c.revision == tray.catalog.revision && (!mapping || tray.canStart() && !m.remote && !m.interleaved)
	}
	all := c.ruleChoices(sceneID)
	query := ""
	limited := mapping
	toggle := "仅看未引用"
	if mapping {
		toggle = "仅看可添加"
	}
	for current() {
		rows := filterRules(all, query, mapping, limited)
		items := []menuItem{
			{title: hint, disabled: true},
			{title: fmt.Sprintf("搜索规则…（%d/%d）", len(rows), len(all))},
			{title: "清除搜索", disabled: query == ""},
			{title: toggle, checked: limited},
		}
		if !mapping {
			items = append(items, menuItem{title: "新建手动规则…", disabled: c.remoteEditor || !tray.canStart()})
		}
		items = append(items, menuItem{})
		start := len(items)
		for _, v := range rows {
			items = append(items, menuItem{title: v.title(mapping), disabled: mapping && !v.available()})
		}
		if len(rows) == 0 {
			empty := "没有匹配的规则"
			if len(all) == 0 {
				empty = "暂无规则，可按 F8 新建或导入配置"
			} else if limited {
				empty = "没有匹配的规则，可取消上方筛选查看全部状态"
			}
			items = append(items, menuItem{title: empty, disabled: true})
		}
		i := menu(items)
		if !current() || i < 0 || i >= len(items) || items[i].disabled || items[i].title == "" {
			break
		}
		switch i {
		case 1:
			query = search(query)
		case 2:
			query = ""
		case 3:
			limited = !limited
		case 4:
			return ruleRow{}, !mapping && tray.canStart() && !c.remoteEditor
		default:
			return rows[i-start].rule, true
		}
	}
	return ruleRow{}, false
}

func referenceSearch(query string) string {
	fields := []formField{{Label: "名称、来源或编号", Value: query}}
	if actionForm(tray.hwnd, "搜索引用", "用空格分隔关键词。仅搜索显示文字，保留原场景和映射编号。", fields, "搜索") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

func chooseReference(c catalog, title string, uses []lineUse, menu func([]menuItem) int, search func(string) string, details ...string) lineUse {
	return browseReferences(c, title+" · 已保存的直接引用", "暂无直接引用", uses, menu, search, details...)
}

func browseReferences(c catalog, title, emptyLabel string, uses []lineUse, menu func([]menuItem) int, search func(string) string, details ...string) lineUse {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.catalog.revision == c.revision && tray.phase == phase && sample == previewOnly()
	}
	all := c.referenceChoices(uses)
	query := ""
	for current() {
		rows := filterMembers(all, query, nil, false)
		items := []menuItem{{title: title, disabled: true}, {title: "返回"}}
		if len(all) > 0 {
			items = append(items, menuItem{title: fmt.Sprintf("搜索引用…（%d/%d）", len(rows), len(all))}, menuItem{title: "清除搜索", disabled: query == ""})
		}
		for _, line := range details {
			items = append(items, menuItem{title: line, disabled: true})
		}
		start := len(items)
		for _, r := range rows {
			use := uses[r.ordinal-1]
			active := (use.kind == "mapping" || use.kind == "default") && use.owner == c.active
			items = append(items, menuItem{title: r.label, disabled: use.kind == "", checked: active})
		}
		if len(rows) == 0 {
			empty := "没有匹配的引用"
			if len(all) == 0 {
				empty = emptyLabel
			}
			items = append(items, menuItem{title: empty, disabled: true})
		}
		i := menu(items)
		if !current() || i < 2 || i >= len(items) || items[i].disabled {
			break
		}
		switch i {
		case 2:
			query = search(query)
		case 3:
			query = ""
		default:
			return uses[rows[i-start].ordinal-1]
		}
	}
	return lineUse{}
}
