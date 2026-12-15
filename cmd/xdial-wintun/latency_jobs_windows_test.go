package main

import (
	"strings"
	"testing"
)

func TestTrayLatencyDemo(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	var err error
	tray.sample, err = sampleLibrary()
	if err != nil {
		t.Fatal(err)
	}
	tray.catalog, err = projectLibrary(tray.sample)
	if err != nil {
		t.Fatal(err)
	}
	before := tray.sample
	run := func(steps ...string) {
		t.Helper()
		latencyDemoMenu(func(items []menuItem) int {
			if len(steps) == 0 {
				return -1
			}
			want := steps[0]
			steps = steps[1:]
			for i, item := range items {
				if !item.disabled && strings.HasPrefix(item.title, want) {
					return i
				}
			}
			t.Fatalf("missing %q in %v", want, items)
			return -1
		}, func(string) string { return "自动" })
		if len(steps) != 0 {
			t.Fatal("menu closed early", steps)
		}
	}
	run("筛选列表", "开始当前列表 · 2", "开始整组 · 3", "开始单条", "模拟完成 · 共享线路（3 个任务）")
	run("停止当前列表 · 已完成 1/2", "停止整组 · 已完成 1/3", "开始单条")
	if len(tray.latencyDemo.active) != 1 || len(tray.latencyDemo.probes) != 1 || tray.sample != before || tray.session != (traySession{}) {
		t.Fatal("preview isolation")
	}
	if tray.latencyDemo.results["shared"].milliseconds != 18 {
		t.Fatal("missing shared simulated time")
	}
	run("模拟超时 · 共享线路")
	if !strings.Contains(tray.latencyDemo.results["shared"].label(), "失败 · 超时") || len(tray.latencyDemo.active) != 0 {
		t.Fatal("missing timeout")
	}
	if err = applyChange(catalogEdit{op: "select", id: "direct-scene"}); err != nil || len(tray.latencyDemo.active)+len(tray.latencyDemo.probes)+len(tray.latencyDemo.results) != 0 {
		t.Fatal("catalog change retained demo", err)
	}
	latencyDemoMenu(func([]menuItem) int { tray.catalog.revision[0] ^= 1; return 2 }, nil)
	if len(tray.latencyDemo.active) != 0 {
		t.Fatal("stale menu action")
	}
	tray.options.dir = "non-preview"
	latencyDemoMenu(func([]menuItem) int { t.Fatal("real catalog entered demo"); return -1 }, nil)
}
