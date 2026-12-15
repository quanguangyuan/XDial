package main

import "fmt"

// Resolve a filtered result by its original row in the same catalog snapshot.
func browseLines(c catalog, locked bool, menu func([]menuItem) int, search func(string) string) {
	all := c.lineChoices()
	query := ""
	selected := c.selected().id
	for {
		rows := filterMembers(all, query, nil, false)
		title := "线路管理 · 勾选表示场景单目标 VPN"
		if locked {
			title = "连接期间只读 · 显示已保存的引用"
		}
		items := []menuItem{
			{title: title, disabled: true},
			{title: fmt.Sprintf("搜索线路…（%d/%d）", len(rows), len(all))},
			{title: "清除搜索", disabled: query == ""},
			{title: "新增 VPN 线路…", disabled: locked || c.remoteEditor},
			{title: "全部线路测速范围（仅预览）…"},
			{title: "当前列表测速范围（仅预览）…", disabled: len(rows) == 0}, {},
		}
		start := len(items)
		for _, row := range rows {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s · %d 处引用", row.ordinal, row.label, len(c.lineUses[row.id])), checked: row.id == selected})
		}
		if len(rows) == 0 {
			items = append(items, menuItem{title: "没有匹配的线路", disabled: true})
		}
		i := menu(items)
		if i < 0 || i >= len(items) || items[i].disabled || items[i].title == "" || tray.catalog.revision != c.revision {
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
		case 5:
			showLatencyScope("当前列表", c.latencyScope(rows))
			continue
		}
		l := c.lines[rows[i-start].ordinal-1]
		actions := lineActions(l, locked)
		a := menu(actions)
		if a < 0 {
			continue
		}
		if a >= len(actions) || actions[a].disabled || tray.catalog.revision != c.revision {
			return
		}
		switch a {
		case 0:
			if use := chooseLineUse(c, l, menu); use.kind != "" {
				openLineUse(c, use)
				return
			}
			if tray.catalog.revision != c.revision || tray.quitting {
				return
			}
		case 1:
			message("单条出口预览", c.latencyExit(l.id).description(), 0x40)
		case 2:
			if tray.canStart() {
				showVPNForm(l)
			}
			return
		case 3:
			if tray.canStart() && message("删除线路", "确定删除未使用的线路“"+l.label()+"”？", 0x134) && tray.catalog.revision == c.revision {
				changeOnce(catalogEdit{op: "removeVPN", id: l.id})
				return
			}
		}
	}
}

func lineActions(l lineRow, locked bool) []menuItem {
	items := []menuItem{{title: fmt.Sprintf("查看引用（%d）…", l.refs)}, {title: "单条出口预览…"}}
	if l.kind == "vpn" && !l.remote && !locked {
		items = append(items, menuItem{title: "编辑 VPN 线路…"}, menuItem{title: "删除线路…", disabled: l.refs > 0 || l.protected})
	}
	return items
}

func chooseLineUse(c catalog, l lineRow, menu func([]menuItem) int) lineUse {
	uses := c.lineUses[l.id]
	items := []menuItem{{title: l.label() + " · 已保存的直接引用", disabled: true}, {title: "返回"}}
	for _, use := range uses {
		label := use.label
		var source string
		switch use.kind {
		case "default", "mapping":
			source = c.mappings[use.owner].source
		case "group":
			source = c.line(use.owner).source
		}
		if source != "" {
			label += " · 来源 " + source
		}
		items = append(items, menuItem{title: label, disabled: use.kind == ""})
	}
	if len(uses) == 0 {
		items = append(items, menuItem{title: "暂无直接引用", disabled: true})
	}
	if tray.quitting || tray.catalog.revision != c.revision {
		return lineUse{}
	}
	phase, sample := tray.phase, previewOnly()
	i := menu(items)
	if i < 2 || i >= len(items) || items[i].disabled || tray.quitting || tray.catalog.revision != c.revision || tray.phase != phase || previewOnly() != sample {
		return lineUse{}
	}
	return uses[i-2]
}

// Walk up the group graph iteratively. Following a reference never selects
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
		} else {
			mappingMenuAt(c, sc, use.index)
		}
		return
	}
}
