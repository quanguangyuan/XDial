package main

import (
	"fmt"
	"strings"
)

type sceneChoice struct {
	op    string
	scene sceneRow
}

func sceneSearch(query string) string {
	fields := []formField{{Label: "场景名称、来源或默认线路", Value: query}}
	if actionForm(tray.hwnd, "搜索场景", "用空格分隔关键词。搜索不会切换场景。", fields, "搜索") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

// Keep switching separate from managing a scene. The user must enter edit
// or delete mode explicitly, even if the filter leaves just one match.
func chooseScene(c catalog, menu func([]menuItem) int, search func(string) string) sceneChoice {
	all := c.sceneChoices()
	op, query := "select", ""
	current := func() bool { return c.revision == tray.catalog.revision && tray.canStart() && !tray.quitting }
	for current() {
		rows := filterMembers(all, query, nil, false)
		title := "选择场景 · 手动选择会关闭自动模式"
		if op == "edit" {
			title = "编辑场景 · 保存不切换场景"
		} else if op == "copy" {
			title = "复制本地场景 · 不切换场景"
		} else if op == "remove" {
			title = "删除场景 · 当前场景和订阅场景不可删除"
		}
		items := []menuItem{{title: title, disabled: true}, {title: fmt.Sprintf("搜索场景…（%d/%d）", len(rows), len(all))}, {title: "清除搜索", disabled: query == ""}}
		if op == "select" {
			items = append(items, menuItem{title: "新建并选择场景…"}, menuItem{title: "编辑场景…", disabled: len(all) == 0}, menuItem{title: "删除其他场景…", disabled: len(all) < 2}, menuItem{title: "复制场景…", disabled: len(all) == 0})
		} else {
			items = append(items, menuItem{title: "返回场景列表"})
		}
		items = append(items, menuItem{})
		start := len(items)
		for _, r := range rows {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", r.ordinal, r.label), checked: r.id == c.active, disabled: !c.sceneAllowed(op, r.id)})
		}
		if len(rows) == 0 {
			items = append(items, menuItem{title: "没有匹配的场景", disabled: true})
		}
		i := menu(items)
		if !current() || i < 0 || i >= len(items) || items[i].disabled || items[i].title == "" {
			break
		}
		if i >= start {
			return sceneChoice{op, c.scenes[rows[i-start].ordinal-1]}
		}
		switch i {
		case 1:
			query = search(query)
		case 2:
			query = ""
		case 3:
			if op == "select" {
				return sceneChoice{op: "new"}
			}
			op = "select"
		case 4:
			op = "edit"
		case 5:
			op = "remove"
		case 6:
			op = "copy"
		}
	}
	return sceneChoice{}
}
