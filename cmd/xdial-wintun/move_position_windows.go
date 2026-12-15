package main

import "fmt"

// F5 and F6 use the original ordinal even after filtering. A declined
// confirmation returns to the same search without saving a partial edit.
func chooseMovePosition(c catalog, all []memberChoice, from int, title, note string, filter memberFilter, menu func([]menuItem) int, search func(string) string, confirm func(int, string) bool) int {
	if len(all) < 2 || from < 0 || from >= len(all) {
		return -1
	}
	sample := previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.catalog.revision == c.revision && sample == previewOnly()
	}
	query := ""
	for current() {
		rows := filter(all, query, nil, false)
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
			items = append(items, menuItem{title: "没有匹配的条目", disabled: true})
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
		body := fmt.Sprintf("%s · 完整列表第 %d 条 → 第 %d 条\n%s\n\n移到原第 %d 条%s？\n%s\n\n其他条目相对顺序不变。%s", title, from+1, to+1, all[from].label, to+1, side, all[to].label, note)
		if !confirm(to, body) {
			continue
		}
		if !current() {
			break
		}
		return to
	}
	return -1
}
