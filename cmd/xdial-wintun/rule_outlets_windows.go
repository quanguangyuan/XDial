package main

import (
	"fmt"
	"strings"
)

func outletReferenceSearch(query string) string {
	fields := []formField{{Label: "原引用编号、关键词或筛选条件", Value: query}}
	if actionForm(tray.hwnd, "筛选跨场景映射", "如 #2,5 场景=#1 映射=#2 单目标=来源。单目标可选来源、重复或普通。搜索保留已有勾选。", fields, "筛选") {
		return strings.TrimSpace(fields[0].Value)
	}
	return query
}

func changeRuleOutlets(c catalog, r ruleRow, menu func([]menuItem) int, search func(string) string, form func(uintptr, string, string, []formField, string) bool, notify func(string, string, uintptr) bool, save func(catalogEdit)) {
	changeMappingOutlets(c, r, memberChoice{}, menu, search, form, notify, save)
}

func changeMappingOutlets(c catalog, r ruleRow, source memberChoice, menu func([]menuItem) int, search func(string) string, form func(uintptr, string, string, []formField, string) bool, notify func(string, string, uintptr) bool, save func(catalogEdit)) {
	phase, dir := tray.phase, tray.options.dir
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && tray.options.dir == dir && tray.catalog.revision == c.revision
	}
	var uses []lineUse
	first := formField{Label: "规则", Value: r.label, ReadOnly: true}
	title := "跨场景更换出口"
	lines := c.outletChoices("")
	if source.id != "" {
		title = "跨场景迁移线路映射"
		first.Label = "原出口"
		first.Value = fmt.Sprintf("F3 #%d · %s", source.ordinal, source.label)
		uses = c.lineUses[source.id]
		for i, line := range lines {
			if line.id == source.id {
				lines = append(lines[:i], lines[i+1:]...)
				break
			}
		}
	} else {
		uses = c.ruleUses(r.id)
	}
	if !current() || len(uses) == 0 {
		return
	}
	if len(lines) == 0 {
		notify("暂无可用出口", "请先启用线路或添加组成员。", 0x40)
		return
	}
	fields := outletFields(first, "新出口", lines, "", false)
	if !form(tray.hwnd, title, "下一步选择要更换的映射。只读场景和相同出口不可选。", fields, "下一步") || !current() {
		return
	}
	i := fields[2].Selected
	if i < 0 || i >= len(lines) {
		return
	}
	target := lines[i]
	reviewOutletBatch(c.ruleOutletOptions(uses, target), current, menu, search, save, func(ids []string) (catalogEdit, bool) {
		var e catalogEdit
		var review outletReview
		var ok bool
		if source.id != "" {
			e, review, ok = c.lineOutletDraft(source, target, ids)
		} else {
			e, review, ok = c.ruleOutletDraft(r, uses, target, ids)
		}
		return e, ok && reviewOutletPages(review, len(ids), len(e.sceneBindings), target, current, menu, notify)
	})
}

func changeSceneDefaults(c catalog, target memberChoice, menu func([]menuItem) int, search func(string) string, notify func(string, string, uintptr) bool, save func(catalogEdit)) {
	phase, dir := tray.phase, tray.options.dir
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && tray.options.dir == dir && tray.catalog.revision == c.revision
	}
	if !current() || !c.line(target.id).canStartScene() {
		return
	}
	reviewOutletBatch(c.sceneDefaultOptions(target), current, menu, search, save, func(ids []string) (catalogEdit, bool) {
		e, review, ok := c.sceneDefaultDraft(target, ids)
		total := fmt.Sprintf("%d 个场景", len(ids))
		summary := fmt.Sprintf("将 %s 的默认出口设为 F3 #%d · %s。\n%s\n保留映射和自动选择，不切换场景或发起连接。\n确认全部保存？选“否”返回改选。", total, target.ordinal, reviewLabel(target.label), review.summary())
		return e, ok && reviewChangePages(review.pages, total, "确认批量设置默认出口", summary, current, menu, notify)
	})
}

func reviewOutletBatch(opts memberOptions, current func() bool, menu func([]menuItem) int, search func(string) string, save func(catalogEdit), review func([]string) (catalogEdit, bool)) {
	var change catalogEdit
	selected := reviewBatch(opts, func(items []menuItem) int {
		if !current() {
			return -1
		}
		i := menu(items)
		if !current() {
			return -1
		}
		return i
	}, search, func(ids []string) bool {
		var ok bool
		change, ok = review(ids)
		return ok
	}, "")
	if len(selected) > 0 && current() {
		save(change)
	}
}

func reviewOutletPages(review outletReview, count, scenes int, target memberChoice, current func() bool, menu func([]menuItem) int, notify func(string, string, uintptr) bool) bool {
	summary := fmt.Sprintf("将 %d 个场景的 %d 条映射改用 F3 #%d · %s。\n%s\n保留条件、顺序和默认出口，不切换场景或连接。\n确认全部保存？选“否”返回改选。", scenes, count, target.ordinal, reviewLabel(target.label), review.summary())
	return reviewChangePages(review.pages, fmt.Sprintf("%d 个场景、%d 条映射", scenes, count), "确认跨场景更换出口", summary, current, menu, notify)
}

func reviewChangePages(pages []string, total, title, summary string, current func() bool, menu func([]menuItem) int, notify func(string, string, uintptr) bool) bool {
	if len(pages) == 0 || !current() {
		return false
	}
	if len(pages) == 1 {
		return notify(title, pages[0]+"\n\n"+summary, 0x134) && current()
	}
	for page := 0; current(); {
		last := page == len(pages)-1
		items := []menuItem{{title: fmt.Sprintf("核对第 %d/%d 页 · 共 %s", page+1, len(pages), total), disabled: true},
			{title: "上一页", disabled: page == 0}, {title: "下一页", disabled: last}, {title: "返回改选（保留勾选）"}, {title: "确认全部保存…", disabled: !last}, {}}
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
			return notify(title, summary, 0x134) && current()
		}
	}
	return false
}
