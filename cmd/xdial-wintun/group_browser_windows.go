package main

import (
	"fmt"
	"strings"
)

type groupChoice struct {
	op    string
	group groupRow
}

func groupSearch(query string) string {
	fields := []formField{{Label: "组名称、来源、固定出口或状态", Value: query}}
	if actionForm(tray.hwnd, "搜索线路组", "用空格分隔关键词。搜索不会更改出口。", fields, "搜索") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

func chooseGroup(c catalog, hint string, menu func([]menuItem) int, search func(string) string) groupChoice {
	all := c.groupChoices()
	query := ""
	preview, editable := previewOnly(), tray.canStart()
	current := func() bool {
		return !tray.quitting && c.revision == tray.catalog.revision && previewOnly() == preview && tray.canStart() == editable
	}
	for current() {
		rows := filterMembers(all, query, nil, false)
		items := []menuItem{{title: hint, disabled: true}, {title: fmt.Sprintf("搜索线路组…（%d/%d）", len(rows), len(all))}, {title: "清除搜索", disabled: query == ""}, {title: "新建线路组…", disabled: !editable}}
		if preview {
			items = append(items, menuItem{title: "模拟测速任务（离线）…"})
		}
		items = append(items, menuItem{})
		start := len(items)
		for _, r := range rows {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", r.ordinal, r.label)})
		}
		if len(rows) == 0 {
			items = append(items, menuItem{title: "没有匹配的线路组", disabled: true})
		}
		i := menu(items)
		if !current() || i < 0 || i >= len(items) || items[i].disabled || items[i].title == "" {
			break
		}
		if i >= start {
			return groupChoice{"open", c.groups[rows[i-start].ordinal-1]}
		}
		switch i {
		case 1:
			query = search(query)
		case 2:
			query = ""
		case 3:
			return groupChoice{op: "new"}
		case 4:
			return groupChoice{op: "demo"}
		}
	}
	return groupChoice{}
}

func chooseMemberMove(c catalog, g groupRow, all []memberChoice, from int, menu func([]menuItem) int, search func(string) string, confirm func(string) bool) (catalogEdit, bool) {
	if g.followed || len(all) != len(g.members) {
		return catalogEdit{}, false
	}
	note := "保留自动选择，不启动测速。"
	if !g.automatic {
		note = "固定出口不变 · " + c.line(g.selected).label()
	}
	to := chooseMovePosition(c, all, from, "线路组“"+groupTitle(c.line(g.id))+"”", note, menu, search, func(_ int, body string) bool { return confirm(body) })
	if to < 0 {
		return catalogEdit{}, false
	}
	return catalogEdit{op: "moveMember", id: g.id, index: from, lineID: all[from].id, toIndex: to, toMember: all[to].id}, true
}

func showGroupCopy(c catalog, g groupRow, form func(uintptr, string, string, []formField, string) bool, save func(catalogEdit) error, report func(error)) {
	if g.followed || g.id == "" {
		return
	}
	title := "复制线路组 · " + groupTitle(c.line(g.id))
	hint := fmt.Sprintf("共享 %d 个成员，顺序和出口选择可独立修改。使用默认测速地址，不测速，不改变场景。", len(g.members))
	showCopyForm(c, catalogEdit{op: "copyGroup", id: g.id, name: c.groupCopyName(g.id)}, title, hint, errGroupCopyName, form, save, report)
}

// Use the same candidate set as Add, including restrictions from automatic ancestors.
func chooseReplacement(c catalog, g groupRow, index int, available []memberChoice, menu func([]menuItem) int, search func(string) string, confirm func(string) bool) (catalogEdit, bool) {
	if g.followed || index < 0 || index >= len(g.members) || len(available) == 0 {
		return catalogEdit{}, false
	}
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && sample == previewOnly() && tray.catalog.revision == c.revision
	}
	old := g.members[index]
	title := fmt.Sprintf("%s · 第 %d 个成员 · %s", groupTitle(c.line(g.id)), index+1, c.line(old).label())
	note := "固定出口不变 · " + c.line(g.selected).label()
	if g.automatic {
		note = "保留自动选择，不启动测速。"
	} else if old == g.selected {
		note = "固定出口将同步改为新成员。"
	}
	query := ""
	for current() {
		rows := filterMembers(available, query, nil, false)
		items := []menuItem{{title: title, disabled: true}, {title: fmt.Sprintf("搜索替换线路或组…（%d/%d）", len(rows), len(available))}, {title: "清除搜索", disabled: query == ""}}
		start := len(items)
		for _, r := range rows {
			items = append(items, menuItem{title: fmt.Sprintf("F3 第 %d 条 · %s", r.ordinal, r.label)})
		}
		if len(rows) == 0 {
			items = append(items, menuItem{title: "没有匹配的线路或组", disabled: true})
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
		target := rows[i-start]
		body := fmt.Sprintf("%s\n替换为 %s\n\n%s\n本组有 %d 处直接引用。其他成员位置不变，原线路或组仍保留。确认替换？", title, items[i].title, note, len(c.lineUses[g.id]))
		if !confirm(body) {
			continue
		}
		if !current() {
			break
		}
		return catalogEdit{op: "replaceMember", id: g.id, previousLineID: old, index: index, lineID: target.id}, true
	}
	return catalogEdit{}, false
}

func chooseMemberCopy(c catalog, from groupRow, menu func([]menuItem) int, searchGroup, searchMember func(string) string, confirm func(string) bool) (catalogEdit, bool) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && sample == previewOnly() && tray.catalog.revision == c.revision
	}
	all := c.groupChoices()
	query := ""
	for current() {
		rows := filterMembers(all, query, nil, false)
		items := []menuItem{{title: "复制成员 · " + groupTitle(c.line(from.id)) + " · 选择目标组", disabled: true}, {title: "搜索目标组…"}, {title: "清除搜索", disabled: query == ""}}
		start := len(items)
		for _, r := range rows {
			g := c.groups[r.ordinal-1]
			title := fmt.Sprintf("%d. %s", r.ordinal, r.label)
			if g.id == from.id {
				title += " · 源组"
			}
			items = append(items, menuItem{title: title, disabled: g.id == from.id || g.followed})
		}
		if len(rows) == 0 {
			items = append(items, menuItem{title: "没有匹配的线路组", disabled: true})
		}
		i := menu(items)
		if !current() || i < 0 || i >= len(items) || items[i].disabled {
			break
		}
		switch i {
		case 1:
			query = searchGroup(query)
			continue
		case 2:
			query = ""
			continue
		}
		r := rows[i-start]
		to := c.groups[r.ordinal-1]
		options, duplicates := c.copyChoices(from, to, r.ordinal)
		ids := reviewGroupMembers(options, func(items []menuItem) int {
			if !current() {
				return -1
			}
			choice := menu(items)
			if !current() {
				return -1
			}
			return choice
		}, searchMember, func(ids []string) bool { return confirm(c.copyReview(from, to, options, duplicates, ids)) })
		if len(ids) > 0 && current() {
			return catalogEdit{op: "addMembers", id: to.id, memberIDs: ids}, true
		}
	}
	return catalogEdit{}, false
}

func showGroupSelection(c catalog, g groupRow, menu func([]menuItem) int, search func(string) string, confirm func(string) bool, form func(uintptr, string, string, []formField, string) bool, save func(catalogEdit) error, report func(error)) {
	if g.followed || len(g.members) == 0 {
		return
	}
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && sample == previewOnly() && tray.catalog.revision == c.revision
	}
	opts := c.groupSelectionOptions(g)
	title := "另存为新组 · " + groupTitle(c.line(g.id))
	ids := reviewGroupMembers(opts, func(items []menuItem) int {
		if !current() {
			return -1
		}
		i := menu(items)
		if !current() {
			return -1
		}
		return i
	}, search, func(ids []string) bool {
		header := fmt.Sprintf("%s\n按原顺序复制 %d 项，原组不变。\n%s\n确认后填写新组名称。\n", title, len(ids), c.groupSelectionNote(g, ids))
		return confirm(memberReviewList(header, opts.available, ids))
	})
	if len(ids) == 0 || !current() {
		return
	}
	hint := fmt.Sprintf("复制 %d 项，使用默认测速地址。%s", len(ids), c.groupSelectionNote(g, ids))
	showCopyForm(c, catalogEdit{op: "copyGroupSelection", id: g.id, memberIDs: ids, name: c.groupCopyName(g.id)}, title, hint, errGroupCopyName, form, save, report)
}
