package main

import (
	"strings"
	"testing"
)

func chooseMapping(c catalog, sceneID string, all []memberChoice, title string, locked, fixed bool, menu func([]menuItem) int, search func(string) string) int {
	action, _ := chooseMappingScope(c, sceneID, all, -1, title, locked, fixed, menu, search)
	return action
}

func TestTrayMappingBrowser(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := catalog{}
	tray.catalog = c
	rows := []memberChoice{{"a", "First", 1}, {"b", "Hidden", 2}, {"a", "Last", 3}}
	step := 0
	i := chooseMapping(c, c.active, rows, "test", false, false, func(items []menuItem) int {
		step++
		if step == 1 {
			return 1
		}
		if step != 2 || len(items) != 9 || !strings.HasPrefix(items[8].title, "3.") {
			t.Fatal(items)
		}
		return 8
	}, func(string) string { return "#3 last" })
	if i != 2 {
		t.Fatal(i)
	}
	body := mappingConfirmation("demo", rows, i, 1)
	if !strings.Contains(body, "原第 2 条 → 第 3 条 · Hidden") || !strings.Contains(body, "Last") || strings.Contains(body, "First") {
		t.Fatal(body)
	}
	if chooseMapping(c, c.active, rows, "test", false, true, func([]menuItem) int { return 3 }, nil) != -1 {
		t.Fatal("add in interleaved mode")
	}
	if chooseMapping(c, c.active, rows, "test", true, true, func([]menuItem) int { return 8 }, nil) != 0 {
		t.Fatal("missing read-only inspection")
	}
	if chooseMapping(c, c.active, rows, "test", false, false, func([]menuItem) int { tray.catalog.revision[0]++; return 8 }, nil) != -1 {
		t.Fatal("stale choice")
	}
}

func TestTrayMappingBatch(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	sc := sceneRow{id: "s"}
	c := catalog{}
	c.mappings = map[string]mappingRow{"s": {interleaved: true, bindings: []bindingRow{{"r", "east", 1}, {"x", "west", 0}, {"r", "north", 1}}}}
	tray.catalog = c
	tray.phase = trayIdle
	all := []memberChoice{{"r", "First", 1}, {"x", "Middle", 2}, {"r", "Last", 3}}
	if chooseMapping(c, c.active, all, "scene", false, true, func([]menuItem) int { return 4 }, nil) != len(all)+1 {
		t.Fatal("interleaved outlet replacement")
	}
	if chooseMapping(c, c.active, all, "scene", true, true, func([]menuItem) int { return 4 }, nil) != -1 {
		t.Fatal("locked batch")
	}
	step := 0
	got := chooseBindingBatch(c, sc, all, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 2
		case 2:
			return 5
		case 3:
			return 3
		case 4:
			if items[9].checked || !items[11].checked {
				t.Fatal("duplicate rules aliased")
			}
			return 9
		case 5:
			return 4
		case 6:
			if len(items) != 11 || !items[9].checked || !items[10].checked {
				t.Fatal(items)
			}
			return 1
		}
		t.Fatal("extra menu")
		return -1
	}, func(string) string { return "第 3 条" })
	if len(got) != 2 || got[0] != (bindingTarget{0, "r", "east"}) || got[1] != (bindingTarget{2, "r", "north"}) {
		t.Fatal(got)
	}
	if chooseBindingBatch(c, sc, all, func([]menuItem) int { tray.catalog.revision[0]++; return 5 }, nil) != nil {
		t.Fatal("stale selection")
	}
	tray.catalog = c
	m := c.mappings["s"]
	m.remote = true
	c.mappings["s"] = m
	if chooseBindingBatch(c, sc, all, func([]menuItem) int { t.Fatal("subscription edit"); return -1 }, nil) != nil {
		t.Fatal("subscription")
	}
}

func TestTrayMappingRemoval(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	sc := sceneRow{id: "s", name: "Sample"}
	c := catalog{scenes: []sceneRow{sc}}
	m := mappingRow{bindings: []bindingRow{{"r", "east", 1}, {"x", "west", 0}, {"r", "north", 1}}}
	c.mappings = map[string]mappingRow{"s": m}
	tray.catalog = c
	tray.phase = trayIdle
	all := []memberChoice{{"r", "Match east", 1}, {"x", "Middle", 2}, {"r", "Match north", 3}}
	for _, fixed := range []bool{true, false} {
		i := chooseMapping(c, c.active, all, "scene", false, fixed, func([]menuItem) int { return 5 }, nil)
		if fixed && i != -1 || !fixed && i != len(all)+2 {
			t.Fatal("remove action", i)
		}
	}
	step, reviews := 0, 0
	got := pickBindingBatch(c, sc, all, all, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 2
		case 2:
			return 5
		case 3:
			return 1
		case 4:
			if !items[4].checked || len(items) != 11 || !items[9].checked || !items[10].checked {
				t.Fatal(items)
			}
			return 1
		}
		t.Fatal("extra menu")
		return -1
	}, func(string) string { return "Match" }, func(body string) bool {
		reviews++
		if !strings.Contains(body, "保存后无可拨 VPN") || !strings.Contains(body, "3. Match north") || strings.Contains(body, "Middle") || !strings.Contains(body, "保留 1 条") {
			t.Fatal(body)
		}
		return reviews == 2
	})
	if len(got) != 2 || got[0].index != 0 || got[1].index != 2 {
		t.Fatal(got)
	}
	step = 0
	got = pickBindingBatch(c, sc, all, all, func([]menuItem) int {
		step++
		if step == 1 {
			return 5
		}
		return 1
	}, nil, func(body string) bool {
		if !strings.Contains(body, "清空") {
			t.Fatal(body)
		}
		tray.catalog.revision[0]++
		return true
	})
	if got != nil {
		t.Fatal("stale confirmation")
	}
	tray.catalog = c
	m.interleaved = true
	c.mappings["s"] = m
	pickBindingBatch(c, sc, all, all, func([]menuItem) int { t.Fatal("interleaved removal"); return -1 }, nil, func(string) bool { return true })
}

func TestTrayBatchAddMappings(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := ruleBrowserFixture()
	sc := sceneRow{id: "a", name: "Test"}
	tray.catalog = c
	tray.phase = trayIdle
	if chooseMapping(c, c.active, nil, "test", false, false, func([]menuItem) int { return 6 }, nil) != 3 {
		t.Fatal("empty scene cannot add")
	}
	if chooseMapping(c, c.active, nil, "test", false, true, func([]menuItem) int { return 6 }, nil) != -1 {
		t.Fatal("interleaved add")
	}
	step := 0
	ids := chooseRulesForBatch(c, sc, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 8
		case 2:
			return 1
		case 3:
			return 6
		case 4:
			if len(items) != 9 || !items[8].disabled || !strings.Contains(items[8].title, "已停用") {
				t.Fatal(items)
			}
			return 3
		case 5:
			return 2
		case 6:
			if len(items) != 9 || !items[7].checked || !items[8].checked {
				t.Fatal(items)
			}
			return 0
		}
		t.Fatal("extra menu")
		return -1
	}, func(string) string { return "West" })
	if len(ids) != 2 || ids[0] != "west" || ids[1] != "unused" {
		t.Fatal(ids)
	}
	if chooseRulesForBatch(c, sc, func([]menuItem) int { tray.catalog.revision[0]++; return 3 }, nil) != nil {
		t.Fatal("stale batch")
	}
	tray.catalog = c
	for _, m := range []mappingRow{{remote: true}, {interleaved: true}} {
		c.mappings["a"] = m
		chooseRulesForBatch(c, sc, func([]menuItem) int { t.Fatal("locked edit"); return -1 }, nil)
	}
}

func TestTrayMappingMove(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	sc := sceneRow{id: "s"}
	c := catalog{scenes: []sceneRow{sc}}
	c.mappings = map[string]mappingRow{"s": {bindings: []bindingRow{{"r", "east", 1}, {"x", "west", 0}, {"r", "north", 1}}}}
	tray.catalog = c
	tray.phase = trayIdle
	all := []memberChoice{{"r", "First", 1}, {"x", "Middle", 2}, {"r", "Last", 3}}
	step, checks := 0, 0
	move, ok := chooseMappingMove(c, sc, all, 0, func(items []menuItem) int {
		step++
		if step == 1 {
			if !items[3].disabled {
				t.Fatal("same position")
			}
			return 1
		}
		if step > 3 || len(items) != 4 || !strings.Contains(items[3].title, "第 3 条") {
			t.Fatal(items)
		}
		return 3
	}, func(string) string { return "#3" }, func(body string) bool {
		checks++
		if !strings.Contains(body, "保存后无可拨 VPN") || !strings.Contains(body, "原第 2 条 → 第 1 条 · Middle") || !strings.Contains(body, "原第 3 条之后") || !strings.Contains(body, "First") || !strings.Contains(body, "Last") {
			t.Fatal(body)
		}
		return checks == 2
	})
	if !ok || move.op != "moveBinding" || move.id != "s" || len(move.bindingTargets) != 2 || move.bindingTargets[0] != (bindingTarget{0, "r", "east"}) || move.bindingTargets[1] != (bindingTarget{2, "r", "north"}) {
		t.Fatal(move)
	}
	for _, invalidate := range []func(){func() { tray.phase = trayOnline }, func() { tray.catalog.revision[0]++ }, func() { tray.quitting = true }} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		if _, ok := chooseMappingMove(c, sc, all, 2, func([]menuItem) int { return 3 }, nil, func(body string) bool {
			if !strings.Contains(body, "原第 1 条之前") {
				t.Fatal(body)
			}
			invalidate()
			return true
		}); ok {
			t.Fatal("stale confirmation")
		}
	}
}

func TestTrayMappingInspect(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := ruleUseFixture()
	c.rules[0].summary = "手动规则 · 已启用"
	tray.catalog = c
	tray.phase = trayOnline
	all := c.mappingChoices("a", map[string]string{"east": "Same", "west": "Alt"})
	for _, action := range []int{3, 4, 5, 6, 7, 10} {
		got := chooseMapping(c, c.active, all, "test", true, true, func(items []menuItem) int {
			if items[10].disabled {
				t.Fatal("inspection blocked")
			}
			return action
		}, nil)
		if action == 10 && got != 2 || action != 10 && got != -1 {
			t.Fatal(action, got)
		}
	}
	step := 0
	next := inspectMapping(c, c.scene("a"), 2, func(items []menuItem) int {
		step++
		if step > 2 || !strings.Contains(items[0].title, "映射 3") || !strings.Contains(items[5].title, "手动规则") || !strings.Contains(items[6].title, "2 个场景") || !items[5].disabled {
			t.Fatal(items)
		}
		if step == 1 {
			return 2
		}
		if len(items) != 8 || !strings.Contains(items[7].title, "Beta") {
			t.Fatal(items)
		}
		return 7
	}, func(string) string { return "beta" })
	if next.kind != "mapping" || next.owner != "b" || next.index != 0 || tray.catalog.active != "a" || tray.phase != trayOnline {
		t.Fatal(next)
	}
	if chooseMapping(c, c.active, all, "test", true, true, func([]menuItem) int { tray.phase = trayIdle; return 7 }, nil) != -1 {
		t.Fatal("phase change")
	}
	if inspectMapping(c, c.scene("a"), 0, func([]menuItem) int { tray.catalog.revision[0]++; return 7 }, nil).kind != "" {
		t.Fatal("stale jump")
	}
}

func TestTrayMappingOutlet(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	_, c := lineBrowserGroupFixture(t)
	tray.catalog = c
	tray.phase = trayOnline
	step := 0
	got := inspectReadOnlyMapping(c, c.scene("b"), 1, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			if len(items) != 2 || !strings.Contains(items[1].title, "出口详情") {
				t.Fatal(items)
			}
			return 1
		case 2:
			if !strings.Contains(items[0].title, "映射 2") {
				t.Fatal(items)
			}
			return 2
		case 3:
			if !strings.Contains(items[len(items)-1].title, "成员 2") {
				t.Fatal(items)
			}
			return len(items) - 1
		}
		t.Fatal("unexpected menu")
		return -1
	}, func(string) string { return "成员 2" })
	if got.kind != "group" || got.owner != "parent" || got.index != 1 || tray.phase != trayOnline || tray.catalog.active != c.active {
		t.Fatal(got)
	}
	if inspectReadOnlyMapping(c, c.scene("b"), 1, func([]menuItem) int { tray.phase = trayIdle; return 1 }, nil).kind != "" {
		t.Fatal("phase changed")
	}
	if inspectOutlet(c, c.scene("b"), 1, func(items []menuItem) int { tray.catalog.revision[0]++; return len(items) - 1 }, nil).kind != "" {
		t.Fatal("stale outlet")
	}
}

func TestTrayDefaultOutlet(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	_, c := lineBrowserGroupFixture(t)
	tray.catalog = c
	tray.phase = trayIdle
	sc := c.scene("a")
	if chooseMapping(c, c.active, nil, "默认出口", false, false, func(items []menuItem) int {
		if items[0].disabled {
			t.Fatal("empty scene")
		}
		return 0
	}, nil) != 4 {
		t.Fatal("default entry")
	}
	var got catalogEdit
	defaultOutletMenu(c, sc, func([]menuItem) int { return 2 }, func(_ uintptr, _, _ string, fields []formField, _ string) bool {
		if !fields[0].ReadOnly || !fields[1].FilterNext {
			t.Fatal("editable title")
		}
		for i, row := range c.outletChoices("") {
			if row.id == "free" {
				fields[2].Selected = i
				return true
			}
		}
		return false
	}, func(_ string, body string, _ uintptr) bool { return strings.Contains(body, "原默认出口") }, func(e catalogEdit) { got = e })
	if got.op != "defaultOutlet" || got.id != "a" || got.previousLineID != "g" || got.lineID != "free" {
		t.Fatal(got)
	}
	for _, remote := range []bool{true, false} {
		m := c.mappings["a"]
		m.remote = remote
		c.mappings["a"] = m
		if !remote {
			tray.phase = trayOnline
		}
		defaultOutletMenu(c, sc, func(items []menuItem) int {
			if !items[2].disabled || items[1].disabled {
				t.Fatal(items)
			}
			return 2
		}, nil, nil, nil)
	}
	step := 0
	use := defaultOutletMenu(c, sc, func(items []menuItem) int {
		step++
		if step == 1 {
			return 1
		}
		if !strings.Contains(items[0].title, "默认出口") {
			t.Fatal(items)
		}
		return len(items) - 1
	}, nil, nil, nil)
	if use.kind != "group" || use.owner != "parent" {
		t.Fatal(use)
	}
	tray.phase = trayIdle
	defaultOutletMenu(c, sc, func([]menuItem) int { return 2 }, func(uintptr, string, string, []formField, string) bool { tray.catalog.revision[0]++; return true }, nil, nil)
}

func TestTrayVPNPreview(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	e := catalogEdit{op: "defaultOutlet", id: "a", previousLineID: "direct", lineID: "free"}
	tray.catalog = c
	tray.phase = trayIdle
	count := 0
	save := func(edit catalogEdit) {
		if edit.lineID != "free" {
			t.Fatal("wrong edit")
		}
		count++
	}
	reviewOutlet(c, e, "change", func(body string) bool {
		if !strings.Contains(body, "Free") || strings.Contains(body, ".invalid") {
			t.Fatal("unsafe preview")
		}
		return true
	}, save)
	reviewOutlet(c, e, "change", func(string) bool { return false }, save)
	for _, invalidate := range []func(){func() { tray.phase = trayOnline }, func() { tray.quitting = true }, func() { tray.catalog.revision[0]++ }} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		reviewOutlet(c, e, "change", func(string) bool { invalidate(); return true }, save)
	}
	if count != 1 {
		t.Fatal(count)
	}
}

func TestMappingBrowserReorderWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	sc := sceneRow{id: "s"}
	all := []memberChoice{{"r", "First", 1}, {"x", "Middle", 2}, {"r", "Last", 3}}
	for _, mode := range []string{"save", "cancel", "phase", "stale", "quit", "sample", "remote", "interleaved", "locked"} {
		m := mappingRow{remote: mode == "remote", interleaved: mode == "interleaved", bindings: []bindingRow{{"r", "east", 1}, {"x", "west", 0}, {"r", "east", 2}}}
		c := catalog{scenes: []sceneRow{sc}}
		c.mappings = map[string]mappingRow{"s": m}
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		tray.options.dir = ""
		if mode == "locked" {
			tray.phase = trayOnline
		}
		blocked := m.remote || m.interleaved || mode == "locked"
		action := chooseMapping(c, c.active, all, "scene", m.remote, m.interleaved, func(items []menuItem) int { return 7 }, nil)
		if blocked && action != -1 || !blocked && action != len(all)+5 {
			t.Fatal(mode, action)
		}
		step := 0
		e, ok := chooseMappingReorder(c, sc, all, all, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				return 9
			case 2:
				return 7
			case 3:
				return 0
			case 4:
				if len(items) != 6 || !strings.Contains(items[5].title, "Middle") {
					t.Fatal(items)
				}
				return 5
			case 5:
				if !items[2].checked || len(items) != 9 {
					t.Fatal(items)
				}
				return 5
			}
			t.Fatal(mode, step)
			return -1
		}, nil, func(body string) bool {
			if !strings.Contains(body, "规则优先级") || !strings.Contains(body, "原第 2 条 → 第 3 条 · Middle") || !strings.Contains(body, "保存后无可拨 VPN") {
				t.Fatal(body)
			}
			switch mode {
			case "phase":
				tray.phase = trayOnline
			case "stale":
				tray.catalog.revision[0]++
			case "sample":
				tray.options.dir = "synthetic"
			case "quit":
				tray.quitting = true
			}
			return mode != "cancel"
		})
		if ok != (mode == "save") || blocked && step != 0 {
			t.Fatal(mode, step)
		}
		if ok && (e.op != "reorderBindings" || len(e.bindingTargets) != 3 || e.bindingTargets[0].index != 0 || e.bindingTargets[1].index != 2 || e.bindingTargets[2].index != 1) {
			t.Fatal(e)
		}
	}
}

func TestMappingBrowserNumberedReorderWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	sc := sceneRow{id: "s"}
	c := catalog{scenes: []sceneRow{sc}}
	c.mappings = map[string]mappingRow{"s": {bindings: []bindingRow{{"r", "a", 0}, {"r", "b", 1}, {"r", "c", 2}, {"r", "d", 0}}}}
	tray.catalog = c
	tray.phase = trayIdle
	all := []memberChoice{{"r", "A", 1}, {"r", "B", 2}, {"r", "C", 3}, {"r", "D", 4}}
	step, search := 0, 0
	e, ok := chooseMappingReorder(c, sc, all, all, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 1
		case 2:
			if len(items) != 9 || items[7].title != "1. A" || items[8].title != "3. C" {
				t.Fatal(items)
			}
			return 3
		case 3:
			return 0
		case 4:
			return 1
		case 5:
			if len(items) != 6 || !strings.Contains(items[5].title, "原第 4 项之前") {
				t.Fatal(items)
			}
			return 5
		}
		t.Fatal(step)
		return -1
	}, func(string) string {
		search++
		if search == 1 {
			return "#3,1"
		}
		return "#4"
	}, func(string) bool { return true })
	if !ok || len(e.bindingTargets) != 4 {
		t.Fatal(e)
	}
	for pos, original := range []int{1, 0, 2, 3} {
		if e.bindingTargets[pos].index != original {
			t.Fatal(e)
		}
	}
}

func TestMappingBrowserBatchDraftWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	sc := sceneRow{id: "a", name: "Test"}
	c := ruleBrowserFixture()
	c.scenes = []sceneRow{sc}
	c.lines = []lineRow{{id: "old", name: "Old", enabled: true}, {id: "new", name: "New", enabled: true}}
	c.mappings[sc.id] = mappingRow{bindings: []bindingRow{{"east", "old", 1}, {"east", "old", 2}}}
	all := c.mappingChoices(sc.id, map[string]string{"east": "East"})
	for _, adding := range []bool{false, true} {
		for _, mode := range []string{"save", "discard", "revision", "phase", "quit", "sample"} {
			tray.catalog = c
			tray.phase = trayIdle
			tray.quitting = false
			tray.options.dir = ""
			pickAll, proceed, only, start, cancel := 5, 1, 4, 9, 7
			if adding {
				pickAll, proceed, only, start, cancel = 3, 0, 2, 7, 5
			}
			menus, forms, previews, saves := 0, 0, 0, 0
			menu := func(items []menuItem) int {
				menus++
				if menus > 7 {
					t.Fatal("unexpected menu", mode, adding)
				}
				if menus == 1 {
					return pickAll
				}
				if forms > 0 && (!items[only].checked || len(items) != start+2 || !items[start].checked || !items[start+1].checked) {
					t.Fatal("lost original selection", mode, items)
				}
				if mode == "discard" && previews == 1 {
					return cancel
				}
				return proceed
			}
			form := func(_ uintptr, _, hint string, fields []formField, _ string) bool {
				forms++
				if !strings.Contains(hint, "已选 2 条") {
					t.Fatal(hint)
				}
				if forms == 1 {
					return false
				}
				if !adding && forms == 2 {
					fields[2].Selected = 0
					return true
				}
				if previews == 1 && (fields[1].Value != "New" || fields[2].Selected != 1) {
					t.Fatal("lost outlet draft")
				}
				fields[1].Value = "New"
				fields[2].Selected = 1
				if mode == "revision" {
					tray.catalog.revision[0]++
				}
				return true
			}
			notify := func(_, body string, flags uintptr) bool {
				if flags == 0x40 {
					if adding || !strings.Contains(body, "均使用") {
						t.Fatal(body)
					}
					return false
				}
				previews++
				if !strings.Contains(body, "New") || !strings.Contains(body, "单目标") && !strings.Contains(body, "无可拨 VPN") {
					t.Fatal(body)
				}
				switch mode {
				case "phase":
					tray.phase = trayFailed
				case "quit":
					tray.quitting = true
				case "sample":
					tray.options.dir = "synthetic"
				}
				return previews == 2 || mode != "save" && mode != "discard"
			}
			editMappingBatch(c, sc, all, all, adding, menu, nil, form, notify, func(e catalogEdit) {
				saves++
				if e.lineID != "new" {
					t.Fatal(e)
				}
				if adding {
					if e.op != "addBindings" || len(e.ruleIDs) != 2 || e.ruleIDs[0] != "west" || e.ruleIDs[1] != "unused" {
						t.Fatal(e)
					}
				} else if e.op != "setBindings" || len(e.bindingTargets) != 2 || e.bindingTargets[0].index != 0 || e.bindingTargets[1].index != 1 {
					t.Fatal(e)
				}
			})
			if mode == "save" && (saves != 1 || previews != 2) || mode != "save" && saves != 0 || mode == "revision" && previews != 0 {
				t.Fatal(mode, adding, saves, previews)
			}
		}
	}
}

func TestMappingBrowserSingleOutletWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := ruleBrowserFixture()
	c.scenes = []sceneRow{{id: "a", defaultID: "old"}}
	c.lines = []lineRow{{id: "old", name: "Old", enabled: true}, {id: "new", name: "New", enabled: true}, {id: "last", name: "Last", enabled: true}}
	c.mappings["a"] = mappingRow{bindings: []bindingRow{{"east", "old", 1}, {"east", "old", 2}}}
	all := c.mappingChoices("a", map[string]string{"east": "East"})
	for _, original := range []catalogEdit{{op: "defaultOutlet", id: "a", lineID: "old"}, {op: "setBinding", id: "a", ruleID: "east", index: 1, lineID: "old"}, {op: "addBinding", id: "a", ruleID: "west"}} {
		for _, mode := range []string{"save", "cancel", "revision", "phase", "quit", "sample"} {
			tray.catalog = c
			tray.phase = trayIdle
			tray.quitting = false
			tray.options.dir = ""
			prompts, previews, saves, unchanged := 0, 0, 0, 0
			form := func(_ uintptr, _, _ string, fields []formField, _ string) bool {
				prompts++
				if prompts > 3 {
					t.Fatal("unexpected prompt")
				}
				if prompts == 1 && original.lineID != "" {
					if fields[2].Selected != 0 {
						t.Fatal("missing original")
					}
					return true
				}
				if previews == 0 {
					fields[1].Value = "New"
					fields[2].Selected = 1
					if mode == "revision" {
						tray.catalog.revision[0]++
					}
					return true
				}
				if fields[1].Value != "New" || fields[2].Selected != 1 {
					t.Fatal("lost draft")
				}
				fields[1].Value = ""
				fields[2].Selected = 2
				return mode != "cancel"
			}
			notify := func(_, body string, flags uintptr) bool {
				if flags == 0x40 {
					unchanged++
					return false
				}
				previews++
				switch mode {
				case "phase":
					tray.phase = trayFailed
				case "sample":
					tray.options.dir = "synthetic"
				case "quit":
					tray.quitting = true
				}
				return previews == 2 || mode != "save" && mode != "cancel"
			}
			editSingleOutlet(c, original, all, "West", form, notify, func(e catalogEdit) {
				saves++
				if e.lineID != "last" || original.op == "setBinding" && (len(e.bindingTargets) != 1 || e.bindingTargets[0].index != 1) {
					t.Fatal(e)
				}
			})
			if mode == "save" && saves != 1 || mode != "save" && saves != 0 || mode == "revision" && previews != 0 || original.lineID != "" && unchanged != 1 {
				t.Fatal(mode, original.op, previews, saves, unchanged)
			}
		}
	}
}

func TestMappingBrowserStructuredWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := ruleUseFixture()
	c.active = "b"
	tray.catalog = c
	tray.phase = trayIdle
	tray.quitting = false
	all := c.mappingChoices("a", map[string]string{"east": "Same", "west": "Same"})
	step := 0
	result := chooseMapping(c, "a", all, "test", true, true, func(items []menuItem) int {
		step++
		if step == 1 {
			return 1
		}
		if len(items) != 9 || !strings.HasPrefix(items[8].title, "3.") {
			t.Fatal(items)
		}
		return 8
	}, func(string) string { return "规则=#1 出口=#2 条件=有" })
	if result != 2 || tray.catalog.active != "b" {
		t.Fatal(result)
	}
	m := c.mappings["a"]
	m.remote = false
	c.mappings["a"] = m
	step = 0
	targets := reviewBindingBatch(c, c.scene("a"), all, all, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 2
		case 2:
			if len(items) != 10 || !strings.HasPrefix(items[9].title, "3.") {
				t.Fatal(items)
			}
			return 5
		case 3:
			return 1
		}
		return -1
	}, func(string) string { return "规则=#1" }, nil, "p", nil)
	if len(targets) != 1 || targets[0] != (bindingTarget{2, "east", "q"}) {
		t.Fatal(targets)
	}
}

func TestMappingBrowserBatchScopeWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := ruleUseFixture()
	sc := c.scene("a")
	m := c.mappings[sc.id]
	m.remote = false
	c.mappings[sc.id] = m
	tray.catalog = c
	tray.phase = trayIdle
	tray.quitting = false
	all := c.mappingChoices(sc.id, map[string]string{"east": "Match", "west": "Hidden"})
	for _, action := range []int{4, 5} {
		step := 0
		result, scope := chooseMappingScope(c, sc.id, all, -1, "test", false, false, func(items []menuItem) int {
			step++
			if step == 1 {
				return 1
			}
			return action
		}, func(string) string { return "规则=#1" })
		if result != len(all)+action-3 || len(scope) != 2 || scope[1].ordinal != 3 {
			t.Fatal(result, scope)
		}
		step = 0
		menu := func(items []menuItem) int {
			step++
			switch step {
			case 1:
				if !strings.Contains(items[0].title, "2/3") {
					t.Fatal(items)
				}
				return 2
			case 2:
				if len(items) != 10 || !strings.HasPrefix(items[9].title, "3.") {
					t.Fatal(items)
				}
				return 3
			case 3:
				if len(items) != 11 || !strings.HasPrefix(items[9].title, "1.") || !strings.HasPrefix(items[10].title, "3.") {
					t.Fatal(items)
				}
				return 5
			case 4:
				return 1
			}
			return -1
		}
		search := func(string) string { return "条件=2" }
		var targets []bindingTarget
		if action == 5 {
			targets = pickBindingBatch(c, sc, all, scope, menu, search, func(body string) bool {
				if !strings.Contains(body, "保留 1 条") || strings.Contains(body, "Hidden") || strings.Contains(body, "清空") {
					t.Fatal(body)
				}
				return true
			})
		} else {
			targets = reviewBindingBatch(c, sc, all, scope, menu, search, nil, "", nil)
		}
		if len(targets) != 2 || targets[0].index != 0 || targets[1].index != 2 {
			t.Fatal(targets)
		}
	}
	step := 0
	i, scope := chooseMappingScope(c, sc.id, all, -1, "test", false, false, func(items []menuItem) int {
		step++
		if step == 1 {
			return 1
		}
		if !items[4].disabled || !items[5].disabled {
			t.Fatal(items)
		}
		return 5
	}, func(string) string { return "#99" })
	if i != -1 || len(scope) != 0 {
		t.Fatal(i, scope)
	}
}

func TestMappingBrowserScopedReorderWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := ruleUseFixture()
	sc := c.scene("a")
	m := c.mappings[sc.id]
	m.remote = false
	c.mappings[sc.id] = m
	tray.catalog = c
	tray.phase = trayIdle
	tray.quitting = false
	all := c.mappingChoices(sc.id, map[string]string{"east": "Match", "west": "Anchor"})
	for _, q := range []string{"#99", "规则=#1"} {
		step := 0
		action, scope := chooseMappingScope(c, sc.id, all, -1, "test", false, false, func(items []menuItem) int {
			step++
			if step == 1 {
				return 1
			}
			return 7
		}, func(string) string { return q })
		if q == "#99" {
			if action != -1 || len(scope) != 0 {
				t.Fatal(action, scope)
			}
			continue
		}
		if action != len(all)+5 || len(scope) != 2 {
			t.Fatal(action, scope)
		}
		step = 0
		edit, ok := chooseMappingReorder(c, sc, all, scope, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				if len(items) != 9 || !strings.HasPrefix(items[7].title, "1.") || !strings.HasPrefix(items[8].title, "3.") {
					t.Fatal(items)
				}
				return 1
			case 2:
				if !items[3].disabled {
					t.Fatal(items)
				}
				return 1
			case 3:
				return 3
			case 4:
				if len(items) != 9 || items[0].disabled || !items[7].checked || !items[8].checked {
					t.Fatal(items)
				}
				return 0
			case 5:
				if len(items) != 6 || !strings.Contains(items[5].title, "原第 2 项之前") || !strings.Contains(items[5].title, "Anchor") {
					t.Fatal(items)
				}
				return 5
			}
			return -1
		}, func(prev string) string {
			if prev == "" {
				return "#2"
			}
			return ""
		}, func(body string) bool { return strings.Contains(body, "原第 2 条 → 第 3 条") })
		if !ok || len(edit.bindingTargets) != 3 || edit.bindingTargets[0].index != 0 || edit.bindingTargets[1].index != 2 || edit.bindingTargets[2].index != 1 {
			t.Fatal(step, edit)
		}
	}
}

func TestMappingBrowserPositionFiltersWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := ruleUseFixture()
	sc := c.scene("a")
	m := c.mappings[sc.id]
	m.remote = false
	c.mappings[sc.id] = m
	tray.catalog = c
	tray.phase = trayIdle
	tray.quitting = false
	all := c.mappingChoices(sc.id, nil)
	step := 0
	move, ok := chooseMappingMove(c, sc, all, 0, func(items []menuItem) int {
		step++
		if step == 1 {
			return 1
		}
		if len(items) != 4 || !strings.Contains(items[3].title, "第 3 条") {
			t.Fatal(items)
		}
		return 3
	}, func(string) string { return "规则=#1 出口=#2" }, func(string) bool { return true })
	if !ok || len(move.bindingTargets) != 2 || move.bindingTargets[1].index != 2 {
		t.Fatal(move)
	}
	step = 0
	edit, ok := chooseMappingReorder(c, sc, all, all, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 1
		case 2:
			if len(items) != 9 {
				t.Fatal(items)
			}
			return 3
		case 3:
			return 0
		case 4:
			return 1
		case 5:
			if len(items) != 6 || !strings.Contains(items[5].title, "原第 2 项之前") {
				t.Fatal(items)
			}
			return 5
		}
		return -1
	}, func(string) string {
		if step == 1 {
			return "规则=#1"
		}
		return "出口=#2"
	}, func(string) bool { return true })
	if !ok || len(edit.bindingTargets) != 3 || edit.bindingTargets[1].index != 2 || edit.bindingTargets[2].index != 1 {
		t.Fatal(edit)
	}
}

func TestMappingBrowserNumbersWindows(t *testing.T) {
	c := ruleUseFixture()
	rows := c.mappingChoices("a", map[string]string{"east": "Same", "west": "Same"})
	for _, text := range []string{mappingConfirmation("test", rows, 2, 3), mappingRemovalSummary("test", rows, []bindingTarget{{2, "east", "q"}})} {
		if !strings.Contains(text, "Same · F8 #1 · 2 个条件 → F3 #2") || strings.Contains(text, "SENSITIVE") {
			t.Fatal(text)
		}
	}
}

func TestMappingBrowserVPNSourceWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, _ := mappingSourceFixture(t)
	for i, l := range c.lines {
		if l.id == "free" {
			c.lines[i].insecure = true
		}
	}
	tray.catalog = c
	tray.phase = trayIdle
	tray.quitting = false
	all := c.mappingChoices("a", nil)
	step := 0
	idx := chooseMapping(c, "a", all, "test", true, true, func(items []menuItem) int {
		step++
		if !strings.Contains(items[0].title, "F6 第 1 条映射 · F8 #1（不可拨）") {
			t.Fatal(items[0])
		}
		switch step {
		case 1:
			if len(items) != 10 || !strings.Contains(items[8].title, "【单目标来源】") || strings.Contains(items[9].title, "【单目标来源】") {
				t.Fatal(items)
			}
			return 1
		case 2:
			if len(items) != 9 || !strings.HasPrefix(items[8].title, "2.") || strings.Contains(items[8].title, "【单目标来源】") {
				t.Fatal(items)
			}
			return 8
		}
		return -1
	}, func(string) string { return "单目标=重复" })
	if idx != 1 || step != 2 || strings.Contains(all[0].label, "【单目标来源】") {
		t.Fatal(idx, step, all)
	}
}

func TestMappingPagesWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, all := longMappingFixture()
	tray.catalog, tray.phase, tray.quitting = c, trayIdle, false
	step := 0
	result, _ := chooseMappingScope(c, "a", all, 24, "test", true, true, func(items []menuItem) int {
		step++
		last := len(items) - 1
		switch step {
		case 1, 4:
			if !strings.Contains(items[last].title, "25. 【引用】") || !items[4].disabled || !items[9].disabled {
				t.Fatal(items)
			}
			if step == 4 {
				return last
			}
			return 8
		case 2:
			if items[10].disabled || !strings.Contains(items[10].title, "#25") {
				t.Fatal(items)
			}
			return 1
		case 3:
			if !strings.HasPrefix(items[last].title, "2.") {
				t.Fatal(items)
			}
			return 2
		}
		return -1
	}, func(string) string { return "#2" })
	if result != 24 || strings.Contains(all[24].label, "【引用】") {
		t.Fatal(result, all[24])
	}
	step = 0
	action, scope := chooseMappingScope(c, "a", all, 24, "test", false, false, func(items []menuItem) int {
		step++
		if step == 1 {
			return 1
		}
		if !strings.Contains(items[9].title, "2/2") || !strings.Contains(items[4].title, "13 条") {
			t.Fatal(items)
		}
		return 4
	}, func(string) string { return "规则=#1" })
	if action != len(all)+1 || len(scope) != 13 || scope[12] != all[24] {
		t.Fatal(action, scope)
	}
	for _, selectAll := range []bool{true, false} {
		got := choosePagedBatchForTest(t, c, all, scope, selectAll)
		want := 2
		if selectAll {
			want = 13
		}
		if len(got) != want || got[0].index != 0 || got[want-1].index != 24 {
			t.Fatal(got)
		}
	}
	if i, _ := chooseMappingScope(c, "a", all, -1, "test", false, false, func([]menuItem) int { tray.catalog.revision[0]++; return 9 }, nil); i != -1 {
		t.Fatal("stale page")
	}
}

func choosePagedBatchForTest(t *testing.T, c catalog, all, scope []memberChoice, selectAll bool) []bindingTarget {
	t.Helper()
	step := 0
	return pickBindingBatch(c, c.scene("a"), all, scope, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			if !strings.Contains(items[5].title, "13 条") {
				t.Fatal(items)
			}
			if selectAll {
				return 5
			}
			return 11
		case 2:
			if !items[11].checked {
				t.Fatal(items)
			}
			return 10
		case 3:
			if len(items) != 12 || items[11].checked != selectAll || !strings.HasPrefix(items[11].title, "25.") {
				t.Fatal(items)
			}
			if selectAll {
				return 1
			}
			return 11
		case 4:
			return 4
		case 5:
			if len(items) != 11 || !items[9].checked || !items[10].checked {
				t.Fatal(items)
			}
			return 1
		}
		return -1
	}, nil, nil)
}
