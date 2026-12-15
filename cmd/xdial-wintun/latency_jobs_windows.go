package main

import (
	"fmt"
	"time"
)

// Drive completions explicitly. No worker, timer or network is involved.
func latencyDemoMenu(menu func([]menuItem) int, search func(string) string) {
	c, rows := latencyDemoCatalog()
	jobs := &tray.latencyDemo
	revision := tray.catalog.revision
	query := ""
	current := func() bool { return previewOnly() && !tray.quitting && tray.catalog.revision == revision }
	for current() {
		visible := filterMembers(rows, query, nil, false)
		items := []menuItem{{title: fmt.Sprintf("离线模拟 · %d 个任务 · %d 个独立目标", len(jobs.active), len(jobs.probes)), disabled: true}}
		var actions []func()
		add := func(title string, disabled bool, action func()) {
			items = append(items, menuItem{title: title, disabled: disabled})
			actions = append(actions, action)
		}
		add(fmt.Sprintf("筛选列表…（%d/%d）", len(visible), len(rows)), false, func() { query = search(query) })
		control := func(title string, key latencyControl, scope latencyScope) {
			if j := jobs.active[key]; j != nil {
				add(fmt.Sprintf("停止%s · 已完成 %d/%d", title, j.total-len(j.pending), j.total), false, func() { jobs.stop(key, j) })
			} else {
				add(fmt.Sprintf("开始%s · %d 个目标", title, len(scope.targets)), len(scope.targets) == 0, func() { jobs.start(key, scope) })
			}
		}
		control("整组", latencyControl{group: "demo"}, c.latencyScope(rows))
		control("当前列表", latencyControl{group: "demo", filtered: true}, c.latencyScope(visible))
		for _, row := range rows {
			exit := c.latencyExit(row.id)
			name := c.line(row.id).name
			if exit.reason != "" {
				add(name+" · 暂无优选，无法单测", true, nil)
				continue
			}
			control("单条 · "+name, latencyControl{group: "demo", line: row.id}, exit.scope)
		}
		for i, l := range c.lines {
			if !l.standalone {
				continue
			}
			add(l.name+" · "+jobs.results[l.id].label(), true, nil)
			if p := jobs.probes[l.id]; p != nil {
				add(fmt.Sprintf("模拟完成 · %s（%d 个任务）", l.name, p.owners), false, func() { jobs.finish(p, latencyResult{at: time.Now(), milliseconds: 18 + i*7}) })
				add("模拟超时 · "+l.name, false, func() { jobs.finish(p, latencyResult{at: time.Now(), timeout: true}) })
			}
		}
		i := menu(items)
		if i <= 0 || i >= len(items) || items[i].disabled || !current() {
			return
		}
		actions[i-1]()
	}
}
