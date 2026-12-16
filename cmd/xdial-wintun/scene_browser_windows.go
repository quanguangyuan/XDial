package main

import (
	"fmt"
	"strings"
)

func sceneFilterSearch(query string) string {
	fields := []formField{{Label: "编号、名称、来源或筛选条件", Value: query}}
	if actionForm(tray.hwnd, "筛选场景", "空格组合，如 #2,5 来源=本地 默认=直连 VPN=可拨。可拨仅检查本地配置。", fields, "筛选") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

func chooseScene(c catalog, menu func([]menuItem) int, search func(string) string) sceneChoice {
	phase, dir := tray.phase, tray.options.dir
	current := func() bool {
		return c.revision == tray.catalog.revision && tray.canStart() && !tray.quitting && phase == tray.phase && dir == tray.options.dir
	}
	return browseScenes(c, current, menu, search)
}

func chooseSceneMove(c catalog, id string, menu func([]menuItem) int) (catalogEdit, bool) {
	rows := c.sceneChoices()
	for i, r := range rows {
		if r.id != id || !c.sceneAllowed("move", id) {
			continue
		}
		items := []menuItem{{title: fmt.Sprintf("%d. %s · 不切换当前场景", i+1, r.label), disabled: true}}
		for n, j := range []int{i - 1, i + 1} {
			label := []string{"上移", "下移"}[n]
			disabled := j < 0 || j >= len(rows)
			if !disabled {
				label += fmt.Sprintf(" · 与第 %d 项交换 · %s", j+1, rows[j].label)
				disabled = !c.sceneAllowed("move", rows[j].id)
			}
			items = append(items, menuItem{title: label, disabled: disabled})
		}
		a := menu(items)
		if a < 1 || a > 2 || items[a].disabled {
			break
		}
		return catalogEdit{op: []string{"sceneUp", "sceneDown"}[a-1], index: i, id: id}, true
	}
	return catalogEdit{}, false
}

// Inspect a scene without going through F2's activation or edit actions.
// Both preview modes keep the same filter and original scene ordinals.
func chooseRoutingScene(c catalog, hint string, preview bool, menu func([]menuItem) int, search func(string) string) sceneChoice {
	op := "mapping"
	if preview {
		op = "plan"
	}
	return pickRoutingScene(c, hint, op, "", menu, search)
}

func pickRoutingScene(c catalog, hint, op, resourceID string, menu func([]menuItem) int, search func(string) string) sceneChoice {
	all := c.sceneChoices()
	query := ""
	preview := op == "plan"
	editable, sample := tray.canStart(), previewOnly()
	current := func() bool {
		return !tray.quitting && c.revision == tray.catalog.revision && sample == previewOnly() && editable == tray.canStart()
	}
	for current() {
		rows := c.filterScenes(all, query)
		title := hint
		if op == "compare" {
			title = "域名与 IP 对比 · 选择场景，仅离线计算"
		}
		items := []menuItem{
			{title: title, disabled: true},
			{title: fmt.Sprintf("搜索场景…（%d/%d）", len(rows), len(all)), disabled: len(all) == 0},
			{title: "清除搜索", disabled: query == ""},
		}
		if preview {
			action := "域名与 IP 对比（仅离线）…"
			if op == "compare" {
				action = "返回分流预览"
			}
			items = append(items, menuItem{title: action, disabled: len(all) == 0})
		}
		items = append(items, menuItem{})
		start := len(items)
		for _, r := range rows {
			item := menuItem{title: fmt.Sprintf("%d. %s", r.ordinal, r.label), checked: r.id == c.active}
			if resourceID != "" {
				sc := c.scenes[r.ordinal-1]
				switch {
				case op == "bindRule":
					if reason := c.ruleBindingBlock(sc.id, resourceID); reason != "" {
						item.disabled = true
						item.title += " · " + reason
					}
				case c.mappings[sc.id].remote:
					item.disabled = true
				case op == "setBindings":
					n := 0
					for _, b := range c.mappings[sc.id].bindings {
						if b.line != resourceID {
							n++
						}
					}
					item.disabled = n == 0
					item.title += fmt.Sprintf(" · 可更换 %d 条", n)
				case op == "addBindings":
					if c.mappings[sc.id].interleaved {
						item.disabled = true
						item.title += " · 交错顺序不可追加"
					}
				case sc.subscriptionDefault:
					item.disabled = true
					item.title += " · 订阅默认出口只读"
				case sc.defaultID == resourceID:
					item.disabled = true
					item.title += " · 已是默认出口"
				}
			}
			items = append(items, item)
		}
		if len(rows) == 0 {
			empty := "没有匹配的场景"
			if len(all) == 0 {
				empty = "请先用 F2 新建场景"
			}
			items = append(items, menuItem{title: empty, disabled: true})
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
			if op == "plan" {
				op = "compare"
			} else {
				op = "plan"
			}
		}
	}
	return sceneChoice{}
}

func reviewSceneRemoval(c catalog, id string, confirm func(string) bool, save func(catalogEdit)) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && tray.catalog.revision == c.revision && previewOnly() == sample
	}
	if !current() {
		return
	}
	if c.scene(id).activation.invalidRegions {
		message("无法删除场景", "地区表无效，无法核对将移除的条件。配置未更改。", 0x30)
		return
	}
	text, ok := c.sceneRemovalSummary(id)
	if ok && confirm(text) && current() {
		save(catalogEdit{op: "removeScene", id: id})
	}
}
