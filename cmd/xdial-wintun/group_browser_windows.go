package main

import (
	"errors"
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
	to := chooseMovePosition(c, all, from, "线路组“"+groupTitle(c.line(g.id))+"”", note, menu, search, confirm)
	if to < 0 {
		return catalogEdit{}, false
	}
	return catalogEdit{op: "moveMember", id: g.id, index: from, lineID: all[from].id, toIndex: to, toMember: all[to].id}, true
}

func showGroupCopy(c catalog, g groupRow, form func(uintptr, string, string, []formField, string) bool, save func(catalogEdit) error, report func(error)) {
	if g.followed || g.id == "" {
		return
	}
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && c.revision == tray.catalog.revision && sample == previewOnly()
	}
	fields := []formField{{Label: "副本名称", Value: c.groupCopyName(g.id)}}
	title := "复制线路组 · " + groupTitle(c.line(g.id))
	hint := fmt.Sprintf("共享 %d 个成员，顺序和出口选择可独立修改。使用默认测速地址，不测速，不改变场景。", len(g.members))
	for current() && form(tray.hwnd, title, hint, fields, "复制") {
		if !current() {
			if !tray.quitting {
				report(errChanged)
			}
			return
		}
		err := save(catalogEdit{op: "copyGroup", id: g.id, name: fields[0].Value})
		if err == nil {
			return
		}
		report(err)
		if errors.Is(err, errChanged) {
			reloadCatalog()
			return
		}
		if !errors.Is(err, errGroupCopyName) {
			return
		}
	}
}
