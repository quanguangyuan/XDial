package main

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
		e, body, ok := c.ruleOutletDraft(r, uses, target, ids)
		if !ok || !notify("确认跨场景更换出口", body, 0x134) {
			return false
		}
		change = e
		return true
	}, "")
	if len(selected) > 0 && current() {
		save(change)
	}
}
