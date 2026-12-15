package main

import (
	"fmt"
	"slices"
	"strings"
)

type groupChoice struct {
	op    string
	group groupRow
	rows  []memberChoice
}

func groupSearch(query string) string {
	fields := []formField{{Label: "组名称、来源、固定出口或状态", Value: query}}
	if actionForm(tray.hwnd, "搜索线路组", "用空格分隔关键词。搜索不会更改出口。", fields, "搜索") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

func groupBrowserSearch(query string) string {
	fields := []formField{{Label: "编号、名称、来源或筛选条件", Value: query}}
	if actionForm(tray.hwnd, "筛选线路组", "空格组合，例如 #2,5 模式=固定 地址=自定义 间隔=5m。批量操作仅限筛选结果。", fields, "筛选") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

func chooseGroup(c catalog, hint string, menu func([]menuItem) int, search func(string) string) groupChoice {
	all := c.groupBrowserRows()
	query := ""
	preview, editable := previewOnly(), tray.canStart()
	current := func() bool {
		return !tray.quitting && c.revision == tray.catalog.revision && previewOnly() == preview && tray.canStart() == editable
	}
	for current() {
		rows := c.filterGroups(all, query)
		items := []menuItem{{title: hint, disabled: true}, {title: fmt.Sprintf("搜索线路组…（%d/%d）", len(rows), len(all))}, {title: "清除搜索", disabled: query == ""}, {title: "新建线路组…", disabled: !editable}}
		suffix := "…"
		if query != "" {
			suffix = fmt.Sprintf("（筛选结果 %d 组）…", len(rows))
		}
		items = append(items, menuItem{title: "多组恢复自动选择" + suffix, disabled: !editable || len(rows) == 0})
		items = append(items, menuItem{title: "批量设置测速间隔" + suffix, disabled: !editable || len(rows) == 0})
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
			return groupChoice{op: "open", group: c.groups[rows[i-start].ordinal-1]}
		}
		switch i {
		case 1:
			query = search(query)
		case 2:
			query = ""
		case 3:
			return groupChoice{op: "new"}
		case 4:
			return groupChoice{op: "automaticGroups", rows: rows}
		case 5:
			return groupChoice{op: "groupIntervals", rows: rows}
		case 6:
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
	to := chooseMovePosition(c, all, from, "线路组“"+groupTitle(c.line(g.id))+"”", note, filterNumberedRows, menu, search, func(_ int, body string) bool { return confirm(body) })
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
	title := fmt.Sprintf("%s · 第 %d 个成员 · %s", groupTitle(c.line(g.id)), index+1, c.line(g.members[index]).label())
	rows := make([]memberChoice, len(available))
	for i, row := range available {
		row.label = fmt.Sprintf("F3 第 %d 条 · %s", row.ordinal, row.label)
		rows[i] = row
	}
	return pickReplacement(title, "搜索替换线路或组", rows, c, menu, search, confirm, func(target memberChoice) (catalogEdit, string, bool) {
		return c.memberReplacementDraft(g, index, target)
	})
}

// F3 fixes the incoming line. F5 fixes the old slot. Both paths review and
// save the same edit using the original member index and ID.
func chooseReplacementSlot(c catalog, g groupRow, number int, target memberChoice, menu func([]menuItem) int, search func(string) string, confirm func(string) bool) (catalogEdit, bool) {
	title := fmt.Sprintf("F5 第 %d 组 · %s · 替换为 F3 第 %d 条 · %s", number, groupTitle(c.line(g.id)), target.ordinal, c.line(target.id).label())
	labels := map[string]string{}
	for _, l := range c.lines {
		labels[l.id] = l.label()
	}
	var rows []memberChoice
	for i, id := range g.members {
		label := fmt.Sprintf("第 %d 个成员 · %s", i+1, labels[id])
		if !g.automatic && g.selected == id {
			label += " · 当前固定出口"
		}
		rows = append(rows, memberChoice{id, label, i + 1})
	}
	return pickReplacement(title, "搜索要替换的成员", rows, c, menu, search, confirm, func(row memberChoice) (catalogEdit, string, bool) {
		return c.memberReplacementDraft(g, row.ordinal-1, target)
	})
}

func pickReplacement(title, prompt string, available []memberChoice, c catalog, menu func([]menuItem) int, search func(string) string, confirm func(string) bool, draft func(memberChoice) (catalogEdit, string, bool)) (catalogEdit, bool) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && sample == previewOnly() && tray.catalog.revision == c.revision
	}
	query := ""
	for current() {
		rows := filterMembers(available, query, nil, false)
		items := []menuItem{{title: title, disabled: true}, {title: fmt.Sprintf("%s…（%d/%d）", prompt, len(rows), len(available))}, {title: "清除搜索", disabled: query == ""}}
		start := len(items)
		for _, r := range rows {
			items = append(items, menuItem{title: r.label})
		}
		if len(rows) == 0 {
			items = append(items, menuItem{title: "没有匹配的结果", disabled: true})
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
		edit, body, ok := draft(rows[i-start])
		if !ok {
			break
		}
		if !confirm(body) {
			continue
		}
		if current() {
			return edit, true
		}
		break
	}
	return catalogEdit{}, false
}

func chooseMemberTransfer(c catalog, from groupRow, move bool, menu func([]menuItem) int, searchGroup, searchMember func(string) string, confirm func(string) bool) (catalogEdit, bool) {
	verb := "复制成员"
	if move {
		if from.followed {
			return catalogEdit{}, false
		}
		verb = "移动成员"
	}
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && sample == previewOnly() && tray.catalog.revision == c.revision
	}
	all := c.groupChoices()
	query := ""
	for current() {
		rows := filterMembers(all, query, nil, false)
		items := []menuItem{{title: verb + " · " + groupTitle(c.line(from.id)) + " · 选择目标组", disabled: true}, {title: "搜索目标组…"}, {title: "清除搜索", disabled: query == ""}}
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
		if move {
			options = transferChoices(from, options)
		}
		ids := reviewGroupMembers(options, func(items []menuItem) int {
			if !current() {
				return -1
			}
			choice := menu(items)
			if !current() {
				return -1
			}
			return choice
		}, searchMember, func(ids []string) bool {
			if move {
				return confirm(c.transferReview(from, to, options, ids))
			}
			return confirm(c.copyReview(from, to, options, duplicates, ids))
		})
		if len(ids) > 0 && current() {
			if move {
				return catalogEdit{op: "transferMembers", id: from.id, targetGroupID: to.id, memberIDs: ids}, true
			}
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

func chooseMemberReorder(c catalog, g groupRow, all []memberChoice, menu func([]menuItem) int, search func(string) string, confirm func(string) bool) (catalogEdit, bool) {
	if g.followed || len(all) < 2 || len(all) != len(g.members) {
		return catalogEdit{}, false
	}
	return chooseRowReorder(c, groupTitle(c.line(g.id)), g.members, all, all, filterNumberedRows, menu, search, confirm, func(ids, next []string, anchor memberChoice) (catalogEdit, string, bool) {
		note := "保留自动选择，不启动测速。"
		if !g.automatic {
			note = "固定出口不变 · " + c.line(g.selected).label()
		}
		return catalogEdit{op: "moveMembers", id: g.id, memberIDs: ids, toMember: anchor.id, toIndex: anchor.ordinal - 1}, note, true
	})
}

func chooseRowReorder(c catalog, title string, order []string, all, movable []memberChoice, filter memberFilter, menu func([]menuItem) int, search func(string) string, confirm func(string) bool, draft func([]string, []string, memberChoice) (catalogEdit, string, bool)) (catalogEdit, bool) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return tray.canStart() && !tray.quitting && phase == tray.phase && sample == previewOnly() && tray.catalog.revision == c.revision
	}
	pick := func(items []menuItem) int {
		if current() {
			if i := menu(items); current() {
				return i
			}
		}
		return -1
	}
	var edit catalogEdit
	ids := reviewGroupMembers(memberOptions{available: movable, reorderTotal: len(all), reorderFilter: filter}, pick, search, func(ids []string) bool {
		selected := map[string]bool{}
		for _, id := range ids {
			selected[id] = true
		}
		var remaining []memberChoice
		for _, r := range all {
			if !selected[r.id] {
				remaining = append(remaining, r)
			}
		}
		after := slices.Index(order, ids[0]) + len(ids)
		contiguous := after >= len(ids) && after <= len(order) && slices.Equal(order[after-len(ids):after], ids)
		query := ""
		for current() {
			rows := filter(remaining, query, nil, false)
			items := []menuItem{{title: title + " · 选择插入位置", disabled: true}, {title: "搜索参照项…"}, {title: "清除搜索", disabled: query == ""}, {title: "移到末尾", disabled: contiguous && after == len(all)}, {title: "返回已选项"}}
			start := len(items)
			for _, r := range rows {
				items = append(items, menuItem{title: fmt.Sprintf("移到原第 %d 项之前 · %s", r.ordinal, r.label), disabled: contiguous && r.ordinal == after+1})
			}
			if len(rows) == 0 {
				items = append(items, menuItem{title: "没有匹配的项目", disabled: true})
			}
			i := pick(items)
			if i < 0 || i >= len(items) || items[i].disabled || i == 4 {
				return false
			}
			switch i {
			case 1:
				query = search(query)
				continue
			case 2:
				query = ""
				continue
			}
			var anchor memberChoice
			if i >= start {
				anchor = rows[i-start]
			}
			next, ok := reorderMembers(order, ids, anchor.id, anchor.ordinal-1)
			if !ok {
				return false
			}
			first := slices.Index(next, ids[0]) + 1
			candidate, note, ok := draft(ids, next, anchor)
			if !ok {
				return false
			}
			body := memberReviewList(fmt.Sprintf("%s · %s\n按原顺序移至第 %d 至 %d 项。\n", title, items[i].title, first, first+len(ids)-1), all, ids) + "\n\n" + note + "\n确认调整顺序？"
			if !confirm(body) || !current() {
				return false
			}
			edit = candidate
			return true
		}
		return false
	})
	return edit, len(ids) > 0 && current()
}
