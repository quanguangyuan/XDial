package main

import (
	"fmt"
	"strings"
)

func editGroupIntervals(c catalog, rows []memberChoice, menu func([]menuItem) int, search func(string) string, form func(uintptr, string, string, []formField, string) bool, notify func(string, string, uintptr) bool, save func(catalogEdit)) {
	phase, dir, sample := tray.phase, tray.options.dir, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canStart() && tray.phase == phase && tray.options.dir == dir && previewOnly() == sample && tray.catalog.revision == c.revision
	}
	fields := []formField{{Label: "新间隔（例如 5m，留空恢复默认 3m）"}}
	for current() && form(tray.hwnd, "批量设置测速间隔", "最长 30 分钟。下一步选择线路组。保留各组地址，不启动测速。", fields, "下一步") && current() {
		value := strings.TrimSpace(fields[0].Value)
		if !validTestInterval(value) {
			notify("间隔无效", "请输入大于零且不超过 30 分钟的间隔，或留空恢复默认值。", 0x30)
			continue
		}
		opts := scopeGroupOptions(c.intervalOptions(value), rows)
		reviewOutletBatch(opts, current, menu, search, save, func(ids []string) (catalogEdit, bool) {
			e, pages, ok := c.intervalDraft(value, ids)
			total := fmt.Sprintf("%d 个线路组", len(ids))
			summary := fmt.Sprintf("将 %s 的测速间隔设为 %s。\n保留各组地址、成员和出口模式，不启动测速。\n确认全部保存？选“否”返回改选。", total, opts.intervalLabel)
			return e, ok && reviewChangePages(pages, total, "确认批量设置间隔", summary, current, menu, notify)
		})
		return
	}
}
