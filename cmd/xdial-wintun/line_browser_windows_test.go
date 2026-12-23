package main

import (
	"strings"
	"testing"
)

func TestTrayLineBrowser(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	tray.catalog = c
	step := 0
	browseLines(c, true, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			if !items[3].disabled || !items[6].disabled || !items[7].disabled {
				t.Fatal("offered add while locked")
			}
			return 1
		case 2:
			if len(items) != 9 || !strings.Contains(items[8].title, "Free") {
				t.Fatal(items)
			}
			return 8
		case 3:
			if len(items) != 2 {
				t.Fatal("offered changes while locked")
			}
			return 0
		case 4:
			if !strings.Contains(items[0].title, "Free") || !strings.Contains(items[2].title, "暂无") {
				t.Fatal(items)
			}
			return 1
		case 5:
			if len(items) != 9 {
				t.Fatal("lost search")
			}
			return 2
		case 6:
			if len(items) != 8+len(c.lines) {
				t.Fatal("reset failed")
			}
			return -1
		}
		t.Fatal("unexpected action")
		return -1
	}, func(string) string { return "vpn free" }, nil)
	if step != 6 || tray.session != (traySession{}) {
		t.Fatal(step)
	}
	l := c.line("free")
	if lineActions(l, false)[7].disabled {
		t.Fatal("unused VPN blocked")
	}
	l.refs = 1
	if !lineActions(l, false)[7].disabled {
		t.Fatal("referenced VPN deletable")
	}
	l.remote = true
	if len(lineActions(l, false)) != 6 || lineActions(l, false)[2].disabled {
		t.Fatal("editable subscription")
	}
	browseLines(c, false, func([]menuItem) int { tray.catalog.revision[0] ^= 1; return 1 }, func(string) string { t.Fatal("stale selection"); return "" }, nil)
}

func TestTrayLineUse(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	_, c := lineBrowserGroupFixture(t)
	tray.catalog = c
	tray.phase = trayOnline
	l := c.line("g")
	for i, want := range c.lineUses[l.id] {
		got := chooseLineUse(c, l, func(items []menuItem) int {
			if len(items) != 7 || !strings.Contains(items[4].title, "来源 Local") || items[4+i].disabled {
				t.Fatal(items)
			}
			return 4 + i
		})
		if got != want {
			t.Fatal(got)
		}
	}
	if chooseLineUse(c, c.line("direct"), func(items []menuItem) int { return len(items) - 1 }).kind != "" {
		t.Fatal("opened download")
	}
	if chooseLineUse(c, l, func([]menuItem) int { tray.phase = trayIdle; return 4 }).kind != "" {
		t.Fatal("phase changed")
	}
	if chooseLineUse(c, l, func([]menuItem) int { tray.catalog.revision[0]++; return 5 }).kind != "" {
		t.Fatal("stale navigation")
	}
}

func TestTrayLineScene(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range c.lines {
		if l.id == "free" || l.id == "q" {
			c.lines[i].name = "Same"
		}
	}
	for _, mode := range []string{"save", "cancel", "stale", "online", "switch"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		step, forms, saves := 0, 0, 0
		browseLines(c, false, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				return 1
			case 2:
				if len(items) != 9 || !strings.Contains(items[8].title, "Same") {
					t.Fatal(items)
				}
				return 8
			case 3:
				if !strings.Contains(items[2].title, "新建场景") || items[2].disabled {
					t.Fatal(items)
				}
				if mode == "stale" {
					tray.catalog.revision[0]++
				}
				if mode == "online" {
					tray.phase = trayOnline
				}
				return 2
			}
			t.Fatal("unexpected menu")
			return -1
		}, func(string) string { return "Same VPN" }, func(sc sceneRow) {
			if sc.id != "" || sc.defaultID != "free" {
				t.Fatal("wrong filtered outlet")
			}
			editSceneForm(c, sc, func(_ uintptr, _, _ string, f []formField) bool {
				forms++
				if len(f) != 5 || f[4].Label != "图标" || f[3].Selected != 1 || c.outletChoices("")[f[2].Selected].id != "free" {
					t.Fatal("wrong initial selection")
				}
				if mode == "cancel" {
					return false
				}
				if mode == "switch" {
					f[3].Selected = 0
				}
				f[0].Value = "New"
				return true
			}, func(body string) bool {
				if !strings.Contains(body, "Same") || strings.Contains(body, ".invalid") {
					t.Fatal(body)
				}
				return true
			}, func(e catalogEdit) error {
				saves++
				if e.id != "" || e.lineID != "free" || e.previousLineID != "" || e.keepSelection != (mode == "save") {
					t.Fatal("wrong scene edit")
				}
				return nil
			})
		})
		if step != 3 || (forms == 1) != (mode != "stale" && mode != "online") || (saves == 1) != (mode == "save" || mode == "switch") {
			t.Fatal(mode, step, forms, saves)
		}
	}
	for _, l := range []lineRow{c.line("off"), {id: "empty", enabled: true, emptyGroup: true}, {}} {
		if !lineActions(l, false)[2].disabled {
			t.Fatal("unavailable outlet")
		}
	}
}

func TestTrayLineSceneOutlet(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	_, c := routingSceneFixture(t)
	target := filterMembers(c.lineChoices(), "free vpn", nil, false)[0]
	for _, mode := range []string{"save", "cancel", "stale", "online", "quit"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		steps, checks, saves := 0, 0, 0
		setSceneOutlet(c, target, func(items []menuItem) int {
			steps++
			if steps == 1 {
				if !items[4].checked || !strings.Contains(items[0].title, "Free") {
					t.Fatal(items)
				}
				return 1
			}
			if steps != 2 || len(items) != 5 || !strings.HasPrefix(items[4].title, "2.") || items[4].disabled {
				t.Fatal(items)
			}
			return 4
		}, func(string) string { return "west" }, func(body string) bool {
			checks++
			if !strings.Contains(body, "West") || !strings.Contains(body, "单目标 VPN 将改变") || strings.Contains(body, ".invalid") {
				t.Fatal(body)
			}
			switch mode {
			case "stale":
				tray.catalog.revision[0]++
			case "online":
				tray.phase = trayOnline
			case "quit":
				tray.quitting = true
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if e.op != "defaultOutlet" || e.id != "b" || e.previousLineID != "direct" || e.lineID != "free" {
				t.Fatal("wrong edit")
			}
		})
		want := 0
		if mode == "save" {
			want = 1
		}
		if saves != want || checks != 1 {
			t.Fatal(mode, checks, saves)
		}
	}
	tray.quitting = false
	tray.phase = trayIdle
	tray.catalog = c
	c.scenes[0].defaultID = "free"
	c.scenes[1].subscriptionDefault = true
	setSceneOutlet(c, target, func(items []menuItem) int {
		if !items[4].disabled || !items[5].disabled {
			t.Fatal(items)
		}
		return 5
	}, nil, nil, nil)
	target.ordinal = 0
	setSceneOutlet(c, target, nil, nil, nil, nil)
}

func TestTrayLineMappings(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	target := filterMembers(c.lineChoices(), "free vpn", nil, false)[0]
	for _, mode := range []string{"save", "cancel", "stale", "online"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		step, checks, saves := 0, 0, 0
		addLineMappings(c, target, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				return 5
			case 2:
				return 8
			case 3:
				return 7
			case 4:
				return 0
			case 5:
				if !items[2].checked || !items[7].checked || !items[8].checked {
					t.Fatal("lost selection")
				}
				if mode == "cancel" {
					return 5
				}
				return 0
			}
			t.Fatal("extra menu")
			return -1
		}, nil, nil, func(body string) bool {
			checks++
			if !strings.Contains(body, "追加 2 条映射") || !strings.Contains(body, "单目标 VPN 将改变") {
				t.Fatal(body)
			}
			if checks == 1 {
				return false
			}
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			if mode == "online" {
				tray.phase = trayOnline
			}
			return true
		}, func(e catalogEdit) {
			saves++
			if e.id != "b" || e.lineID != "free" || strings.Join(e.ruleIDs, ",") != "one,two" {
				t.Fatal("wrong batch")
			}
		})
		want := 0
		if mode == "save" {
			want = 1
		}
		if saves != want || step != 5 {
			t.Fatal(mode, saves, step)
		}
	}
}

func TestTrayReplaceLineMappings(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	c, err := projectLibrary(interleavedFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	target := filterMembers(c.lineChoices(), "direct", nil, false)[0]
	for _, mode := range []string{"save", "cancel", "stale", "online"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		step, checks, saves := 0, 0, 0
		replaceLineMappings(c, target, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				if !items[4].disabled || items[5].disabled || !strings.Contains(items[5].title, "可更换 1 条") {
					t.Fatal(items)
				}
				return 5
			case 2:
				if len(items) != 10 || !strings.HasPrefix(items[9].title, "2.") {
					t.Fatal(items)
				}
				return 5
			case 3:
				return 1
			case 4:
				if !items[4].checked || !items[9].checked {
					t.Fatal("lost selection")
				}
				if mode == "cancel" {
					return 7
				}
				return 1
			}
			t.Fatal("extra menu")
			return -1
		}, nil, nil, func(body string) bool {
			checks++
			if !strings.Contains(body, "1 条映射将改用") || !strings.Contains(body, "保存后无可拨 VPN") {
				t.Fatal(body)
			}
			if checks == 1 {
				return false
			}
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			if mode == "online" {
				tray.phase = trayOnline
			}
			return true
		}, func(e catalogEdit) {
			saves++
			if e.op != "setBindings" || e.lineID != "direct" || len(e.bindingTargets) != 1 || e.bindingTargets[0].index != 1 {
				t.Fatal("wrong save")
			}
		})
		want := 0
		if mode == "save" {
			want = 1
		}
		if step != 4 || saves != want {
			t.Fatal(mode, step, saves)
		}
	}
}

func TestTrayLineGroup(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	c := groupBrowserFixture(t)
	target := filterMembers(c.lineChoices(), "River", nil, false)[0]
	for _, mode := range []string{"save", "cancel", "stale", "online"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		step, checks, saves := 0, 0, 0
		addLineToGroup(c, target, func(items []menuItem) int {
			step++
			if step == 1 {
				if len(items) != 7 || !items[6].disabled || items[5].disabled {
					t.Fatal(items)
				}
				return 1
			}
			if step > 3 || len(items) != 5 || !strings.HasPrefix(items[4].title, "2.") {
				t.Fatal(items)
			}
			if mode == "cancel" && step == 3 {
				return -1
			}
			return 4
		}, func(string) string { return "自动选择" }, func(body string) bool {
			checks++
			if !strings.Contains(body, "River") || !strings.Contains(body, "保留自动选择") || strings.Contains(body, ".invalid") {
				t.Fatal(body)
			}
			if checks == 1 {
				return false
			}
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			if mode == "online" {
				tray.phase = trayOnline
			}
			return true
		}, func(e catalogEdit) {
			saves++
			if e.op != "addMember" || e.id != "auto" || e.lineID != "p" {
				t.Fatal("wrong edit")
			}
		})
		want := 0
		if mode == "save" {
			want = 1
		}
		if step != 3 || saves != want {
			t.Fatal(mode, step, saves)
		}
	}
}

func TestTrayFixedGroupChoice(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	c := groupBrowserFixture(t)
	var target memberChoice
	for _, r := range c.lineChoices() {
		if r.id == "q" {
			target = r
		}
	}
	for _, mode := range []string{"save", "cancel", "stale", "online"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		step, checks, saves := 0, 0, 0
		editLineGroup(c, target, fixGroupOutlet, func(items []menuItem) int {
			step++
			if step == 1 {
				if len(items) != 6 || items[5].disabled {
					t.Fatal(items)
				}
				return 1
			}
			if step > 3 || len(items) != 5 || !strings.HasPrefix(items[4].title, "3.") {
				t.Fatal(items)
			}
			if mode == "cancel" && step == 3 {
				return -1
			}
			return 4
		}, func(string) string { return "North" }, nil, func(body string) bool {
			checks++
			if !strings.Contains(body, "River") || !strings.Contains(body, "原固定出口") || strings.Contains(body, ".invalid") {
				t.Fatal(body)
			}
			if checks == 1 {
				return false
			}
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			if mode == "online" {
				tray.phase = trayOnline
			}
			return true
		}, func(e catalogEdit) {
			saves++
			if e.op != "chooseMember" || e.id != "g" || e.lineID != "q" {
				t.Fatal("wrong edit")
			}
		})
		want := 0
		if mode == "save" {
			want = 1
		}
		if step != 3 || saves != want {
			t.Fatal(mode, step, saves)
		}
	}
}

func TestLineBrowserGroupCreationWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"save", "auto", "cancel", "stale", "online", "quit", "sample", "duplicate"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.options.dir = ""
		tray.quitting = false
		step, forms, reviews, saves, reports := 0, 0, 0, 0, 0
		createLineGroup(c, c.lineChoices(), func(items []menuItem) int {
			step++
			switch step {
			case 1, 3:
				return 1
			case 2, 4:
				if len(items) != 8 {
					t.Fatal(items)
				}
				return 7
			case 5:
				return 0
			}
			t.Fatal(mode)
			return -1
		}, func(old string) string {
			if old == "" {
				return "vmess"
			}
			return "trojan"
		}, func(_ uintptr, _, _ string, f []formField, _ string) bool {
			forms++
			if forms > 2 || !f[1].FilterNext || len(f[2].Choices) != 3 || !strings.Contains(f[2].Choices[2], "自动选择") || !strings.Contains(f[2].Choices[0], "trojan") || !strings.Contains(f[2].Choices[1], "vmess") {
				t.Fatal(mode)
			}
			if mode == "cancel" && forms == 2 {
				return false
			}
			f[0].Value = "New"
			f[2].Selected = 1
			if mode == "auto" {
				f[2].Selected = 2
			}
			return true
		}, func(body string) bool {
			reviews++
			wantNote := "固定出口 · F3"
			if mode == "auto" {
				wantNote = "保存不启动测速"
			}
			if !strings.Contains(body, wantNote) || !strings.Contains(body, "vmess") || strings.Contains(body, "SENSITIVE") {
				t.Fatal(mode)
			}
			switch mode {
			case "cancel":
				return false
			case "stale":
				tray.catalog.revision[0]++
			case "online":
				tray.phase = trayOnline
			case "quit":
				tray.quitting = true
			case "sample":
				tray.options.dir = "synthetic"
			}
			return true
		}, func(e catalogEdit) error {
			saves++
			wantLine := "q"
			if mode == "auto" {
				wantLine = ""
			}
			if e.op != "groupFromLines" || e.name != "New" || e.automaticGroup != (mode == "auto") || e.lineID != wantLine || strings.Join(e.memberIDs, ",") != "p,q" {
				t.Fatal(mode)
			}
			if mode == "duplicate" && saves == 1 {
				return errGroupCopyName
			}
			return nil
		}, func(error) { reports++ })
		want := 0
		if mode == "save" || mode == "auto" {
			want = 1
		}
		if mode == "duplicate" {
			want = 2
			if reports != 1 {
				t.Fatal(mode)
			}
		}
		if saves != want || reviews == 0 {
			t.Fatal(mode)
		}
	}
}

func TestLineBrowserGroupDirectWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	lib := editTestApply(t, routeFixture(t), catalogEdit{op: "addMember", id: "g", lineID: "direct"})
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	tray.phase = trayIdle
	tray.quitting = false
	tray.catalog = c
	step, forms := 0, 0
	createLineGroup(c, c.lineChoices(), func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 1
		case 2:
			if len(items) != 9 || !strings.Contains(items[8].title, "仅限固定组") {
				t.Fatal(items)
			}
			return 3
		case 3:
			return 0
		}
		t.Fatal(step)
		return -1
	}, func(string) string { return "仅限固定组" }, func(_ uintptr, _, hint string, f []formField, _ string) bool {
		forms++
		if len(f[2].Choices) != 2 || !strings.Contains(hint, "只能使用固定出口") {
			t.Fatal(hint)
		}
		f[0].Value = "New"
		f[2].Selected = 2
		return true
	}, nil, nil, nil)
	if forms != 1 {
		t.Fatal(forms)
	}
}

func TestLineBrowserGroupSceneWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"none", "bind", "cancel", "stale", "invalid"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		step, forms, saves := 0, 0, 0
		createLineGroup(c, c.lineChoices(), func(items []menuItem) int {
			step++
			if step == 1 {
				return 7
			}
			return 0
		}, nil, func(_ uintptr, _, _ string, f []formField, _ string) bool {
			forms++
			if forms == 2 {
				return false
			}
			if len(f) != 5 || !f[1].FilterNext || !f[3].FilterNext || f[4].Selected != 0 || !strings.Contains(f[4].Choices[0], "仅建组") || !strings.Contains(f[4].Choices[2], "F2 第 2 项") {
				t.Fatal(mode)
			}
			f[0].Value = "New"
			if mode != "none" {
				f[4].Selected = 2
			}
			if mode == "invalid" {
				f[4].Selected = 3
			}
			return true
		}, func(body string) bool {
			if mode == "none" {
				return strings.Contains(body, "不修改场景")
			}
			if mode == "invalid" || !strings.Contains(body, "F2 第 2 项") || !strings.Contains(body, "新默认出口 · New") || !strings.Contains(body, "无可拨 VPN") || strings.Contains(body, ".invalid") {
				t.Fatal(body)
			}
			if mode == "stale" {
				tray.catalog.revision[0]++
			}
			return mode != "cancel"
		}, func(e catalogEdit) error {
			saves++
			if mode == "bind" && (e.targetSceneID != "b" || e.previousLineID != "direct") || mode == "none" && e.targetSceneID != "" {
				t.Fatal(mode)
			}
			return nil
		}, nil)
		want := 0
		if mode == "bind" || mode == "none" {
			want = 1
		}
		if saves != want {
			t.Fatal(mode, saves)
		}
	}
}

func TestLineBrowserIndirectReferencesWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	_, c := lineBrowserGroupFixture(t)
	c.active = "b"
	for _, mode := range []string{"online", "default", "group", "cancel", "phase", "sample", "quit", "stale"} {
		tray.catalog = c
		tray.quitting = false
		tray.options.dir = ""
		tray.phase = trayIdle
		if mode == "online" {
			tray.phase = trayOnline
		}
		step := 0
		use := chooseLineReferences(c, c.line("p"), func(items []menuItem) int {
			step++
			if step == 1 {
				if len(items) != 7 || !strings.Contains(items[0].title, "直接引用 1 处 · 经线路组 2 处") || !items[5].checked || items[6].checked {
					t.Fatal(mode, items)
				}
				if mode == "group" {
					return 4
				}
				if mode == "cancel" {
					return 1
				}
				return 2
			}
			if step != 2 || len(items) != 5 {
				t.Fatal(mode, items)
			}
			switch mode {
			case "phase":
				tray.phase = trayOnline
			case "sample":
				tray.options.dir = "synthetic"
			case "quit":
				tray.quitting = true
			case "stale":
				tray.catalog.revision[0]++
			}
			return 4
		}, func(string) string {
			if mode == "default" {
				return "经线路组 默认出口"
			}
			return "经线路组 映射 父组已选"
		})
		switch mode {
		case "group":
			if use.kind != "group" || use.owner != "g" || use.index != 0 {
				t.Fatal(mode, use)
			}
		case "online":
			if use.kind != "mapping" || use.owner != "b" || use.index != 1 {
				t.Fatal(mode, use)
			}
		case "default":
			if use.kind != "default" || use.owner != "a" || use.index != -1 {
				t.Fatal(mode, use)
			}
		default:
			if use.kind != "" {
				t.Fatal(mode, use)
			}
		}
	}
	tray.catalog = c
	tray.quitting = false
	tray.phase = trayOnline
	tray.options.dir = ""
	step := 0
	browseLines(c, true, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			for n, l := range c.lines {
				if l.id == "p" {
					return 8 + n
				}
			}
		case 2:
			return 0
		case 3:
			if !strings.Contains(items[0].title, "经线路组 2 处") {
				t.Fatal(items)
			}
			tray.phase = trayIdle
			return 5
		}
		t.Fatal("stale list")
		return -1
	}, nil, nil)
	if step != 3 {
		t.Fatal(step)
	}
}

func TestLineBrowserReplaceMemberWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	c := groupBrowserFixture(t)
	target := filterMembers(c.lineChoices(), "River", nil, false)[0]
	if a := lineActions(c.line(target.id), false); len(a) != 10 || a[8].disabled || !strings.Contains(a[8].title, "替换组成员") {
		t.Fatal(a)
	}
	for _, mode := range []string{"save", "back", "cancel", "stale", "quit", "online", "sample"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		tray.options.dir = ""
		step, checks, saves := 0, 0, 0
		editLineGroup(c, target, replaceGroupMember, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				if len(items) != 7 || !items[4].disabled || !strings.Contains(items[4].title, "空组") || items[5].disabled || !items[6].disabled {
					t.Fatal(items)
				}
				return 1
			case 2:
				if len(items) != 5 || !strings.HasPrefix(items[4].title, "2.") {
					t.Fatal(items)
				}
				return 4
			case 3:
				if !strings.Contains(items[0].title, "F5 第 2 组") {
					t.Fatal(items)
				}
				return 1
			case 4, 5:
				if mode == "back" && step == 5 && len(items) == 5 && !items[2].disabled {
					return -1
				}
				if len(items) != 4 || items[2].disabled || items[3].disabled || !strings.Contains(items[3].title, "vmess") {
					t.Fatal(items)
				}
				if mode == "back" || step == 5 && mode == "cancel" {
					return -1
				}
				return 3
			case 6:
				if mode == "cancel" && len(items) == 5 && !items[2].disabled {
					return -1
				}
			}
			t.Fatal(mode, step)
			return -1
		}, func(string) string { return "自动选择" }, func(string) string { return "vmess" }, func(body string) bool {
			checks++
			if !strings.Contains(body, "保留自动选择") || !strings.Contains(body, "River") || strings.Contains(body, "SENSITIVE") {
				t.Fatal(body)
			}
			if checks == 1 {
				return false
			}
			switch mode {
			case "stale":
				tray.catalog.revision[0]++
			case "online":
				tray.phase = trayOnline
			case "quit":
				tray.quitting = true
			case "sample":
				tray.options.dir = "synthetic"
			}
			return true
		}, func(e catalogEdit) {
			saves++
			if e.op != "replaceMember" || e.previousLineID != "q" || e.id != "auto" || e.index != 0 || e.lineID != "p" {
				t.Fatal(mode)
			}
		})
		want := 0
		if mode == "save" {
			want = 1
		}
		if saves != want {
			t.Fatal(mode, saves)
		}
	}
}

func TestLineBrowserBatchAppendWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := groupBrowserFixture(t)
	for _, mode := range []string{"save", "back", "cancel", "phase", "stale", "quit", "sample", "locked"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.options.dir = ""
		tray.quitting = false
		if mode == "locked" {
			tray.phase = trayOnline
		}
		step, searches, checks, saves := 0, 0, 0, 0
		appendLinesToGroup(c, c.lineChoices(), func(items []menuItem) int {
			step++
			switch step {
			case 1, 3:
				return 1
			case 2, 4:
				if len(items) != 8 {
					t.Fatal(step, items)
				}
				return 7
			case 5:
				if !strings.Contains(items[0].title, "为 2 项") {
					t.Fatal(items)
				}
				return 0
			case 6:
				if len(items) != 7 || items[4].disabled || !items[5].disabled || !items[6].disabled {
					t.Fatal(items)
				}
				return 1
			case 7, 9:
				if len(items) != 5 || items[4].disabled || !strings.Contains(items[4].title, "F5 第 1 组") {
					t.Fatal(items)
				}
				if mode == "back" && step == 7 {
					return 3
				}
				return 4
			case 8:
				if !items[2].checked || !items[7].checked || !items[8].checked {
					t.Fatal(items)
				}
				if mode == "cancel" {
					return 5
				}
				return 0
			}
			t.Fatal(mode, step)
			return -1
		}, func(string) string {
			searches++
			if searches == 1 {
				return "vmess"
			}
			return "River"
		}, func(string) string { return "空组" }, func(body string) bool {
			checks++
			if !strings.Contains(body, "首个新成员") || strings.Index(body, "River") > strings.Index(body, "vmess") || strings.Contains(body, "SENSITIVE") {
				t.Fatal(body)
			}
			switch mode {
			case "phase":
				tray.phase = trayOnline
			case "stale":
				tray.catalog.revision[0]++
			case "quit":
				tray.quitting = true
			case "sample":
				tray.options.dir = "synthetic"
			}
			return mode != "cancel" && (mode != "save" || checks == 2)
		}, func(e catalogEdit) {
			saves++
			if e.op != "addMembers" || e.id != "draft" || strings.Join(e.memberIDs, ",") != "p,q" {
				t.Fatal(mode)
			}
		})
		want := 0
		if mode == "save" || mode == "back" {
			want = 1
		}
		if saves != want || mode == "locked" && step != 0 {
			t.Fatal(mode, step, checks, saves)
		}
	}
}

func TestLineBrowserRemoveGroupWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	for _, mode := range []string{"save", "disabled", "blocked", "cancel", "stale", "sample", "online", "quit", "locked"} {
		_, c := lineBrowserGroupFixture(t)
		var target memberChoice
		for i, r := range c.lineChoices() {
			if r.id == "q" {
				target = r
				if mode == "disabled" {
					c.lines[i].enabled = false
				}
			}
		}
		tray.phase = trayIdle
		tray.catalog = c
		tray.quitting = false
		tray.options.dir = ""
		if mode == "locked" {
			tray.phase = trayOnline
		}
		if actions := lineActions(c.line("q"), false); len(actions) != 10 || actions[9].disabled || !strings.Contains(actions[9].title, "从所在组移除") {
			t.Fatal(actions)
		}
		step, checks, saves := 0, 0, 0
		editLineGroup(c, target, removeGroupMember, func(items []menuItem) int {
			step++
			if step == 1 {
				if len(items) != 6 || !items[4].disabled || items[5].disabled {
					t.Fatal(items)
				}
				if mode == "blocked" {
					return 4
				}
				return 1
			}
			if len(items) != 5 || items[2].disabled || !strings.HasPrefix(items[4].title, "2.") || step > 3 {
				t.Fatal(mode, items)
			}
			if step == 3 && mode == "cancel" {
				return -1
			}
			return 4
		}, func(string) string { return "第 2 个成员" }, nil, func(body string) bool {
			checks++
			if !strings.Contains(body, "F5 第 2 组") || !strings.Contains(body, "其他组成员不变") {
				t.Fatal(body)
			}
			if checks == 1 {
				return false
			}
			switch mode {
			case "stale":
				tray.catalog.revision[0]++
			case "online":
				tray.phase = trayOnline
			case "quit":
				tray.quitting = true
			case "sample":
				tray.options.dir = "synthetic"
			}
			return true
		}, func(e catalogEdit) {
			saves++
			if e.op != "removeMember" || e.id != "g" || e.lineID != "q" {
				t.Fatal(mode)
			}
		})
		wantChecks, wantSaves := 2, 0
		switch mode {
		case "save", "disabled":
			wantSaves = 1
		case "blocked", "locked":
			wantChecks = 0
		case "cancel":
			wantChecks = 1
		}
		if checks != wantChecks || saves != wantSaves {
			t.Fatal(mode, checks, saves)
		}
	}
}

func TestLineBrowserScopedGroupWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := groupBrowserFixture(t)
	tray.catalog = c
	tray.phase = trayIdle
	tray.quitting = false
	rows := filterNumberedRows(c.lineChoices(), "River", nil, false)
	for _, create := range []bool{true, false} {
		step, saves := 0, 0
		menu := func(items []menuItem) int {
			step++
			switch step {
			case 1, 2:
				return 1
			case 3:
				if len(items) != 8 || !strings.Contains(items[7].title, "River") {
					t.Fatal(items)
				}
				return 3
			case 4:
				return 0
			case 5:
				return 1
			case 6:
				if len(items) != 5 || !strings.Contains(items[4].title, "F5 第 1 组") {
					t.Fatal(items)
				}
				return 4
			}
			t.Fatal("unexpected menu")
			return -1
		}
		search := func(string) string {
			if step == 1 {
				return "missing"
			}
			return ""
		}
		confirm := func(body string) bool {
			if !strings.Contains(body, "River") || strings.Contains(body, "vmess") {
				t.Fatal(body)
			}
			return true
		}
		save := func(e catalogEdit) {
			saves++
			if strings.Join(e.memberIDs, ",") != "p" || !create && e.id != "draft" {
				t.Fatal(e)
			}
		}
		if create {
			createLineGroup(c, rows, menu, search, func(_ uintptr, _, _ string, f []formField, _ string) bool {
				f[0].Value = "Filtered"
				if f[2].ordinals[0] != rows[0].ordinal {
					t.Fatal("renumbered")
				}
				return true
			}, confirm, func(e catalogEdit) error { save(e); return nil }, func(err error) { t.Fatal(err) })
		} else {
			appendLinesToGroup(c, rows, menu, search, func(string) string { return "#1 模式=空组" }, confirm, save)
		}
		if saves != 1 {
			t.Fatal(saves)
		}
	}
	for _, action := range []int{6, 7} {
		step := 0
		browseLines(c, false, func(items []menuItem) int {
			step++
			if step == 1 {
				return 1
			}
			if step == 2 {
				if !items[action].disabled {
					t.Fatal("empty scope enabled")
				}
				return action
			}
			t.Fatal("widened empty scope")
			return -1
		}, func(string) string { return "missing" }, nil)
	}
}

func TestLineBrowserReferenceFilterWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	_, c := lineBrowserGroupFixture(t)
	tray.catalog = c
	tray.phase = trayIdle
	tray.quitting = false
	step := 0
	browseLines(c, false, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 1
		case 2:
			if len(items) != 9 || !strings.Contains(items[6].title, "筛选结果 1 条") || !strings.Contains(items[8].title, "vmess") {
				t.Fatal(items)
			}
			return 6
		case 3:
			if len(items) != 8 || !strings.Contains(items[7].title, "vmess") {
				t.Fatal(items)
			}
			return 5
		}
		t.Fatal(step)
		return -1
	}, func(string) string { return "协议=VMESS 引用=组" }, nil)
	if step != 3 {
		t.Fatal(step)
	}
}

func TestLineBrowserVPNOriginNavigationWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	c, _ := mappingSourceFixture(t)
	m := c.mappings["a"]
	m.remote = true
	c.mappings["a"] = m
	c.active = "b"
	for _, tc := range []struct {
		query string
		index int
		stale bool
	}{{"单目标来源", 0, false}, {"重复引用", 1, false}, {"单目标来源", 0, true}} {
		tray.catalog = c
		tray.phase = trayOnline
		session := tray.session
		step := 0
		use := chooseLineReferences(c, c.line("free"), func(items []menuItem) int {
			step++
			if step == 1 {
				return 2
			}
			if step != 2 || len(items) != 5 || items[4].checked || items[4].disabled || !strings.Contains(items[4].title, "订阅只读") || !strings.Contains(items[4].title, tc.query) {
				t.Fatal(tc, items)
			}
			if tc.stale {
				tray.catalog.revision[0]++
			}
			return 4
		}, func(string) string { return tc.query })
		if step != 2 || tray.catalog.active != "b" || tray.phase != trayOnline || tray.session != session {
			t.Fatal(tc, step)
		}
		if tc.stale {
			if use.kind != "" {
				t.Fatal(use)
			}
		} else if use.kind != "mapping" || use.owner != "a" || use.index != tc.index {
			t.Fatal(tc, use)
		}
	}
}

func TestTrayLineBrowserPageReturn(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := pagedLineCatalog()
	tray.catalog = c
	tray.phase = trayIdle
	tray.quitting = false
	step := 0
	created := ""
	browseLines(c, false, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 10
		case 2:
			return 14
		case 3:
			return -1
		case 4:
			if !items[14].checked || !strings.HasPrefix(items[14].title, "28.") {
				t.Fatal(items)
			}
			return 16
		case 5:
			return 2
		}
		t.Fatal("unexpected menu")
		return -1
	}, nil, func(sc sceneRow) { created = sc.defaultID })
	if created != "30" || step != 5 {
		t.Fatal(created, step)
	}
}

func TestTrayLineBrowserVPNIdentity(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	lib, c, row := duplicateVPNFixture(t)
	tray.catalog, tray.phase, tray.quitting, tray.previewLocked = c, trayIdle, false, false
	l := c.lines[row.ordinal-1]
	step := 0
	browseLines(c, false, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 1
		case 2:
			if !strings.Contains(items[8].title, "来源 #2") || !strings.Contains(items[9].title, "来源 #3") {
				t.Fatal("missing numbered sources")
			}
			return 9
		case 3:
			if !strings.HasPrefix(items[0].title, l.actionLabel(row.ordinal)) || items[7].disabled {
				t.Fatal("wrong action identity")
			}
		}
		return -1
	}, func(string) string { return "协议=vpn Free" }, nil)
	if step != 4 {
		t.Fatal(step)
	}
	form := func(_ uintptr, title, hint string, fields []formField) bool {
		if !strings.Contains(title, "F3 #") || len(fields) != 4 || !fields[3].ReadOnly || fields[3].Value != l.actionLabel(row.ordinal) || fields[1].ReadOnly != l.protected {
			t.Fatal("wrong editor identity or protection")
		}
		fields[0].Value = "Renamed"
		return true
	}
	reject := func(catalogEdit) error { t.Fatal("unexpected save"); return nil }
	showVPNForm(l, row.ordinal-1, form, reject)
	dir := tray.options.dir
	showVPNForm(l, row.ordinal, func(w uintptr, title, hint string, fields []formField) bool {
		tray.options.dir = "changed"
		return form(w, title, hint, fields)
	}, reject)
	tray.options.dir = dir
	l.protected = true
	tray.catalog.lines[row.ordinal-1] = l
	if !lineActions(l, false)[7].disabled {
		t.Fatal("protected removal enabled")
	}
	showVPNForm(l, row.ordinal, form, func(e catalogEdit) error { lib = editTestApply(t, lib, e); return nil })
	p := editTestProfile(t, lib)
	if p.FindLine(row.id).Name != "Renamed" || p.FindLine("free").Name != "Free" {
		t.Fatal("wrong line edited")
	}
}

func TestTrayVPNReferencedForm(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	lib := strings.Replace(editFixture, "\"default_line_id\":\"direct\"", "\"default_line_id\":\"free\"", 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	tray.catalog, tray.phase, tray.quitting, tray.previewLocked = c, trayIdle, false, false
	row := c.filterLines(c.lineChoices(), "协议=vpn Free")[0]
	l := c.line(row.id)
	calls := 0
	form := func(_ uintptr, title, hint string, fields []formField) bool {
		calls++
		if len(fields) != 5 || !fields[2].ReadOnly || !strings.Contains(fields[4].Value, "默认线路") || actionTemplate(title, hint, fields, "保存") == nil {
			t.Fatal("missing native reference field")
		}
		fields[0].Value = "Renamed"
		if calls == 1 {
			fields[2].Selected = 1
		}
		return true
	}
	showVPNForm(l, row.ordinal, form, func(catalogEdit) error { t.Fatal("saved forbidden status"); return nil })
	showVPNForm(l, row.ordinal, form, func(e catalogEdit) error { lib = editTestApply(t, lib, e); return nil })
	if got := editTestProfile(t, lib).FindLine(l.id); calls != 2 || !got.Enabled || got.Name != "Renamed" {
		t.Fatal("failed rename")
	}
}

func TestLineBrowserLoginWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	for _, mode := range []string{"open", "cancel", "stale", "online", "sample", "locked", "directory", "preview"} {
		c := loginTestCatalog()
		tray.catalog, tray.phase, tray.options.dir, tray.previewLocked, tray.quitting = c, trayIdle, "synthetic", false, false
		if mode == "sample" {
			tray.options.dir = ""
		}
		step := 0
		got := browseLines(c, mode == "locked", func(items []menuItem) int {
			step++
			switch step {
			case 1:
				return 1
			case 2:
				if len(items) != 9 || !strings.HasPrefix(items[8].title, "30.") {
					t.Fatal(items)
				}
				return 8
			case 3:
				for i, a := range items {
					if !strings.Contains(a.title, "设置此线路账号") {
						continue
					}
					switch mode {
					case "locked", "sample":
						t.Fatal("login visible", mode)
					case "cancel":
						return -1
					case "stale":
						tray.catalog.revision[0]++
					case "online":
						tray.phase = trayOnline
					case "directory":
						tray.options.dir = "another"
					case "preview":
						tray.previewLocked = true
					}
					return i
				}
				if mode != "locked" && mode != "sample" {
					t.Fatal("login missing")
				}
			}
			return -1
		}, func(string) string { return "#30" }, nil)
		var want systemSelection
		if mode == "open" {
			want = c.accountLines(false)[2].selection
		}
		if got != want || step < 3 || !tray.catalog.automatic || tray.catalog.selected().id != "28" || loginWindow != nil {
			t.Fatal(mode, step, got.line)
		}
	}
}
