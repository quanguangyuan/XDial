package main

import "fmt"

func browseSourceResources(c catalog, source memberChoice, current func() bool, menu func([]menuItem) int, search, findUse func(string) string) lineUse {
	lines, rules := c.sourceResources(source.id, false), c.sourceResources(source.id, true)
	showRules := len(lines) == 0 && len(rules) > 0
	queries := map[bool]string{}
	for current() {
		all, kind := lines, "线路"
		if showRules {
			all, kind = rules, "规则集"
		}
		query := queries[showRules]
		rows := filterNumberedRows(all, query, nil, false)
		items := []menuItem{
			{title: fmt.Sprintf("来源 %d · %s", source.ordinal, source.label), disabled: true},
			{title: "返回来源列表"},
			{title: fmt.Sprintf("F3 线路（%d）", len(lines)), checked: !showRules, disabled: !showRules},
			{title: fmt.Sprintf("F8 规则集（%d）", len(rules)), checked: showRules, disabled: showRules},
			{title: fmt.Sprintf("搜索%s…（%d/%d）", kind, len(rows), len(all))},
			{title: "清除搜索", disabled: query == ""},
		}
		start := len(items)
		for _, r := range rows {
			items = append(items, menuItem{title: r.label})
		}
		if len(rows) == 0 {
			title := "没有匹配的" + kind
			if len(all) == 0 {
				title = "该来源没有" + kind
			}
			items = append(items, menuItem{title: title, disabled: true})
		}
		i := menu(items)
		if !current() || i < 2 || i >= len(items) || items[i].disabled {
			break
		}
		switch i {
		case 2, 3:
			showRules = i == 3
		case 4:
			queries[showRules] = search(query)
		case 5:
			queries[showRules] = ""
		default:
			row := rows[i-start]
			var use lineUse
			if showRules {
				use = chooseReference(c, row.label, c.ruleUses(row.id), menu, findUse)
			} else {
				use = chooseLineReferences(c, c.lines[row.ordinal-1], menu, findUse)
			}
			if current() && use.kind != "" {
				return use
			}
		}
	}
	return lineUse{}
}
