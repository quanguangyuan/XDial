package main

import (
	"fmt"
	"strings"
)

func changeRuleOutlets(c catalog, r ruleRow, menu func([]menuItem) int, search func(string) string, form func(uintptr, string, string, []formField, string) bool, notify func(string, string, uintptr) bool, save func(catalogEdit)) {
	phase, dir := tray.phase, tray.options.dir
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && tray.options.dir == dir && tray.catalog.revision == c.revision
	}
	uses := c.ruleUses(r.id)
	lines := c.outletChoices("")
	if !current() || len(uses) == 0 {
		return
	}
	if len(lines) == 0 {
		notify("暂无可用出口", "请先启用线路或添加组成员。", 0x40)
		return
	}
	fields := outletFields(formField{Label: "规则", Value: r.label, ReadOnly: true}, "新出口", lines, "", false)
	if !form(tray.hwnd, "跨场景更换出口", "下一步选择要更换的映射。只读场景和相同出口不可选。", fields, "下一步") || !current() {
		return
	}
	i := fields[2].Selected
	if i < 0 || i >= len(lines) {
		return
	}
	target := lines[i]
	var change catalogEdit
	selected := reviewBatch(c.ruleOutletOptions(uses, target), func(items []menuItem) int {
		if !current() {
			return -1
		}
		return menu(items)
	}, search, func(ids []string) bool {
		if !current() {
			return false
		}
		e, pages, ok := c.ruleOutletDraft(r, uses, target, ids)
		if !ok || !reviewOutletPages(pages, len(ids), len(e.sceneBindings), target, current, menu, notify) {
			return false
		}
		change = e
		return true
	}, "")
	if len(selected) > 0 && current() {
		save(change)
	}
}

func reviewOutletPages(pages []string, count, scenes int, target memberChoice, current func() bool, menu func([]menuItem) int, notify func(string, string, uintptr) bool) bool {
	if len(pages) == 0 || !current() {
		return false
	}
	summary := fmt.Sprintf("将 %d 个场景的 %d 条映射改用 F3 #%d · %s。\n保留条件、顺序和默认出口，不切换场景或连接。\n确认全部保存？选“否”返回改选。", scenes, count, target.ordinal, reviewLabel(target.label))
	if len(pages) == 1 {
		return notify("确认更换出口", pages[0]+"\n\n"+summary, 0x134) && current()
	}
	for page := 0; current(); {
		last := page == len(pages)-1
		items := []menuItem{{title: fmt.Sprintf("核对第 %d/%d 页 · 共 %d 个场景、%d 条映射", page+1, len(pages), scenes, count), disabled: true},
			{title: "上一页", disabled: page == 0}, {title: "下一页", disabled: last}, {title: "返回改选（保留勾选）"}, {title: "确认全部更换…", disabled: !last}, {}}
		for _, line := range strings.Split(pages[page], "\n") {
			items = append(items, menuItem{title: line, disabled: true})
		}
		i := menu(items)
		if !current() || i < 1 || i > 4 || items[i].disabled {
			return false
		}
		switch i {
		case 1:
			page--
		case 2:
			page++
		case 3:
			return false
		case 4:
			return notify("确认跨场景更换出口", summary, 0x134) && current()
		}
	}
	return false
}
