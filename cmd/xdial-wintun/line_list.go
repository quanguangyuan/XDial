package main

import "fmt"

const linePageSize = 12

// Only the displayed rows are paged. Group operations and scope previews
// always receive the complete filtered selection with its F3 ordinals.
type lineList struct {
	all, rows []memberChoice
	query     string
	offset    int
}

func (c catalog) lineList() lineList {
	all := c.lineChoices()
	return lineList{all: all, rows: all}
}

type lineSelection struct {
	action string
	row    memberChoice
	scope  []memberChoice
}

func (b *lineList) choose(c catalog, locked bool, current func() bool, menu func([]menuItem) int, search func(string) string) lineSelection {
	selected := c.selected().id
	for current() {
		rows := b.rows
		title := "线路管理 · 勾选表示场景单目标 VPN"
		if locked {
			title = "连接期间只读 · 显示已保存的引用"
		}
		suffix := "…"
		if b.query != "" || len(rows) > linePageSize {
			suffix = fmt.Sprintf("（筛选结果 %d 条）…", len(rows))
		}
		items := []menuItem{
			{title: title, disabled: true},
			{title: fmt.Sprintf("搜索线路…（%d/%d）", len(rows), len(b.all))},
			{title: "清除搜索", disabled: b.query == ""},
			{title: "新增 VPN 线路…", disabled: locked},
			{title: "全部线路测速范围（仅预览）…"},
			{title: fmt.Sprintf("当前列表测速范围（共 %d 条，仅预览）…", len(rows)), disabled: len(rows) == 0},
			{title: "多选线路新建组" + suffix, disabled: locked || len(rows) == 0},
			{title: "多选线路加入已有组" + suffix, disabled: locked || len(rows) == 0 || len(c.groups) == 0},
		}

		nav := len(items)
		target := -1
		label := "当前场景未选中单目标 VPN"
		if selected != "" {
			label = "当前单目标 VPN 不在结果中"
			for i, row := range rows {
				if row.id == selected {
					target = i - i%linePageSize
					label = fmt.Sprintf("定位当前单目标 VPN · F3 #%d", row.ordinal)
					break
				}
			}
		}
		if len(rows) > linePageSize {
			items = append(items, menuItem{title: "上一页", disabled: b.offset == 0},
				menuItem{title: fmt.Sprintf("下一页（当前 %d/%d）", b.offset/linePageSize+1, (len(rows)+linePageSize-1)/linePageSize), disabled: b.offset+linePageSize >= len(rows)},
				menuItem{title: label, disabled: target < 0 || target == b.offset})
		} else if b.query != "" && selected != "" && target < 0 {
			items[0].title += " · " + label
		}
		start := len(items)
		page := rows[b.offset:min(b.offset+linePageSize, len(rows))]
		for _, row := range page {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s · %d 处直接引用", row.ordinal, row.label, len(c.lineUses[row.id])), checked: selected != "" && row.id == selected})
		}
		if len(rows) == 0 {
			items = append(items, menuItem{title: "没有匹配的线路", disabled: true})
		}
		i := menu(items)
		if i < 0 || i >= len(items) || items[i].disabled || !current() {
			break
		}
		if i >= start {
			return lineSelection{action: "line", row: page[i-start]}
		}
		if i >= nav {
			switch i - nav {
			case 0:
				b.offset -= linePageSize
			case 1:
				b.offset += linePageSize
			case 2:
				b.offset = target
			}
			continue
		}
		switch i {
		case 1:
			if next := search(b.query); next != b.query {
				if !current() {
					return lineSelection{}
				}
				b.query, b.rows, b.offset = next, c.filterLines(b.all, next), 0
			}
		case 2:
			b.query, b.rows, b.offset = "", b.all, 0
		case 3:
			return lineSelection{action: "new"}
		case 4:
			return lineSelection{action: "all", scope: b.all}
		case 5:
			return lineSelection{action: "filtered", scope: rows}
		case 6:
			return lineSelection{action: "createGroup", scope: rows}
		case 7:
			return lineSelection{action: "appendGroup", scope: rows}
		}
	}
	return lineSelection{}
}
