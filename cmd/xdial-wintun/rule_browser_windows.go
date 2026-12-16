package main

import (
	"fmt"
	"strings"
)

func ruleSearch(query string) string {
	return numberedSearch(query, "搜索规则", "编号、名称或来源")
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
			items = append(items, menuItem{title: "新建手动规则…", disabled: !tray.canStart()})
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
			return ruleRow{}, !mapping && tray.canStart()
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
	phase, dir := tray.phase, tray.options.dir
	current := func() bool {
		return !tray.quitting && tray.catalog.revision == c.revision && tray.phase == phase && tray.options.dir == dir
	}
	return c.pickReference(title, emptyLabel, uses, current, menu, search, details...)
}
