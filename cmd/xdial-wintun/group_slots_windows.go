package main

import "fmt"

func changeGroupSlots(c catalog, old memberChoice, menu func([]menuItem) int, search func(string) string, form func(uintptr, string, string, []formField, string) bool, notify func(string, string, uintptr) bool, save func(catalogEdit)) {
	phase, dir := tray.phase, tray.options.dir
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && tray.options.dir == dir && tray.catalog.revision == c.revision
	}
	if !current() {
		return
	}
	var choices []memberChoice
	for _, line := range c.outletChoices("") {
		if line.id != old.id && memberType(c.lines[line.ordinal-1].kind) {
			choices = append(choices, line)
		}
	}
	if len(choices) == 0 {
		notify("暂无可用成员", "请先添加其他可用线路。", 0x40)
		return
	}
	fields := outletFields(formField{Label: "原成员", Value: fmt.Sprintf("F3 #%d · %s", old.ordinal, old.label), ReadOnly: true}, "新成员", choices, "", false)
	if !form(tray.hwnd, "跨组替换成员", "下一步选择直接包含原成员的线路组。", fields, "下一步") || !current() {
		return
	}
	i := fields[2].Selected
	if i < 0 || i >= len(choices) {
		return
	}
	target := choices[i]
	reviewOutletBatch(c.groupSlotOptions(old.id, target), current, menu, search, save, func(ids []string) (catalogEdit, bool) {
		e, pages, ok := c.groupSlotDraft(old, target, ids)
		total := fmt.Sprintf("%d 个线路组", len(ids))
		summary := fmt.Sprintf("在 %s 将 F3 #%d 原位替换为 F3 #%d · %s。\n保留其他成员的位置及原线路，不连接或测速。\n确认全部保存？选“否”返回改选。", total, old.ordinal, target.ordinal, reviewLabel(target.label))
		return e, ok && reviewChangePages(pages, total, "确认跨组替换", summary, current, menu, notify)
	})
}

func removeGroupSlots(c catalog, old memberChoice, menu func([]menuItem) int, search func(string) string, notify func(string, string, uintptr) bool, save func(catalogEdit)) {
	phase, dir := tray.phase, tray.options.dir
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && tray.options.dir == dir && tray.catalog.revision == c.revision
	}
	if !current() {
		return
	}
	reviewOutletBatch(c.groupRemovalOptions(old), current, menu, search, save, func(ids []string) (catalogEdit, bool) {
		e, pages, ok := c.groupRemovalDraft(old, ids)
		total := fmt.Sprintf("%d 个线路组", len(ids))
		summary := fmt.Sprintf("从 %s 移除 F3 #%d · %s。\n保留原线路或子组，不改变其他成员的相对顺序，不连接或测速。\n确认全部保存？选“否”返回改选。", total, old.ordinal, reviewLabel(old.label))
		return e, ok && reviewChangePages(pages, total, "确认跨组移除", summary, current, menu, notify)
	})
}

func fixGroupSlots(c catalog, target memberChoice, menu func([]menuItem) int, search func(string) string, notify func(string, string, uintptr) bool, save func(catalogEdit)) {
	phase, dir, sample := tray.phase, tray.options.dir, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && tray.options.dir == dir && previewOnly() == sample && tray.catalog.revision == c.revision
	}
	if !current() || !c.line(target.id).canStartScene() {
		return
	}
	reviewOutletBatch(c.fixedGroupOptions(target), current, menu, search, save, func(ids []string) (catalogEdit, bool) {
		e, pages, ok := c.fixedGroupDraft(target, ids)
		if !ok {
			return catalogEdit{}, false
		}
		automatic := 0
		for _, slot := range e.groupSlots {
			if slot.automatic {
				automatic++
			}
		}
		total := fmt.Sprintf("%d 个线路组", len(ids))
		summary := fmt.Sprintf("将 %s 的固定出口设为 F3 #%d · %s。\n其中 %d 个组将关闭自动选择。保留成员顺序和测速参数，不连接或测速。\n确认全部保存？选“否”返回改选。", total, target.ordinal, reviewLabel(target.label), automatic)
		return e, reviewChangePages(pages, total, "确认跨组固定出口", summary, current, menu, notify)
	})
}

func restoreAutomaticGroups(c catalog, rows []memberChoice, menu func([]menuItem) int, search func(string) string, notify func(string, string, uintptr) bool, save func(catalogEdit)) {
	phase, dir, sample := tray.phase, tray.options.dir, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && tray.options.dir == dir && previewOnly() == sample && tray.catalog.revision == c.revision
	}
	if !current() {
		return
	}
	reviewOutletBatch(scopeGroupOptions(c.automaticGroupOptions(), rows), current, menu, search, save, func(ids []string) (catalogEdit, bool) {
		e, pages, ok := c.automaticGroupDraft(ids)
		total := fmt.Sprintf("%d 个线路组", len(ids))
		summary := fmt.Sprintf("将 %s 改为自动选择并清除固定出口。\n保留成员顺序和测速参数，不连接或测速。\n确认全部保存？选“否”返回改选。", total)
		return e, ok && reviewChangePages(pages, total, "确认恢复自动选择", summary, current, menu, notify)
	})
}
