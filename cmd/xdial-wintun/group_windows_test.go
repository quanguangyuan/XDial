package main

import (
	"slices"
	"strings"
	"testing"
)

// Exercise menu actions without opening a window or changing a real store.
func TestRouteMemberMenu(t *testing.T) {
	all := []memberChoice{{"a", "Alpha", 1}, {"b", "Beta", 2}, {"c", "Gamma", 3}}
	run := func(actions ...int) []string {
		t.Helper()
		return chooseGroupMembers(memberOptions{available: all}, func(items []menuItem) int {
			if len(actions) == 0 {
				t.Fatal("extra menu")
			}
			i := actions[0]
			actions = actions[1:]
			if i >= len(items) || i >= 0 && items[i].disabled {
				t.Fatal("invalid action", i)
			}
			return i
		}, func(old string) string {
			if old == "" {
				return "beta"
			}
			return ""
		})
	}
	if !slices.Equal(run(9, 1, 3, 2, 0), []string{"b", "c"}) {
		t.Fatal("selection lost across filters")
	}
	if !slices.Equal(run(3, 4, 8, 0), []string{"b"}) {
		t.Fatal("clear")
	}
	if !slices.Equal(run(9, 7, 2, 7, 0), []string{"c"}) {
		t.Fatal("deselect")
	}
	if run(3, -1) != nil || run(3, 5) != nil {
		t.Fatal("cancel")
	}
}

func TestRouteMemberPreviewReadOnly(t *testing.T) {
	for _, tc := range []struct {
		locked, followed, enabled bool
		disabled                  []bool
	}{
		{true, false, true, []bool{true, true, true, true, false, true, true}},
		{false, true, true, []bool{false, true, true, true, false, true, true}},
		{false, false, false, []bool{true, false, false, false, false, false, false}},
	} {
		items := groupMemberActions(tc.locked, tc.followed, tc.enabled, 1, 3)
		if len(items) != len(tc.disabled) {
			t.Fatal("missing preview action")
		}
		for i, item := range items {
			if item.disabled != tc.disabled[i] {
				t.Fatal("unexpected edit permission", i)
			}
		}
	}
}

func TestRouteMemberMenuUnavailable(t *testing.T) {
	options := memberOptions{available: []memberChoice{{"a", "Same", 2}}, blocked: []memberChoice{{"b", "Same · 循环引用", 1}}}
	step := 0
	ids := chooseGroupMembers(options, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 6
		case 2:
			if len(items) != 9 || !items[8].disabled || items[7].disabled {
				t.Fatal(items)
			}
			return 3
		case 3:
			return 2
		case 4:
			if len(items) != 8 || !items[7].checked || !items[6].disabled {
				t.Fatal(items)
			}
			return 0
		}
		t.Fatal("extra menu")
		return -1
	}, nil)
	if !slices.Equal(ids, []string{"a"}) {
		t.Fatal(ids)
	}
	options.available = nil
	ids = chooseGroupMembers(options, func(items []menuItem) int {
		if !items[0].disabled || !items[3].disabled || !items[6].checked || !items[7].disabled {
			t.Fatal(items)
		}
		return 7
	}, nil)
	if len(ids) != 0 {
		t.Fatal("blocked member selected")
	}
}

func TestRouteRemoveMenu(t *testing.T) {
	all := []memberChoice{{"a", "First", 1}, {"b", "Second", 2}, {"c", "Third", 3}}
	opts := removalChoices(groupRow{selected: "b", referenced: true}, all)
	if len(opts.blocked) != 1 || opts.blocked[0].id != "b" {
		t.Fatal(opts)
	}
	step, reviews := 0, 0
	ids := reviewGroupMembers(opts, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			if !items[9].disabled {
				t.Fatal(items)
			}
			return 1
		case 2:
			return 3
		case 3:
			return 1
		case 4:
			return 3
		case 5:
			return 0
		case 6:
			if !items[2].checked || len(items) != 9 || !items[7].checked || !items[8].checked {
				t.Fatal(items)
			}
			return 0
		}
		t.Fatal("extra menu")
		return -1
	}, func(q string) string {
		if q == "" {
			return "Third"
		}
		return "First"
	}, func(ids []string) bool { reviews++; return reviews == 2 })
	if !slices.Equal(ids, []string{"a", "c"}) || reviews != 2 {
		t.Fatal(ids)
	}
	opts = removalChoices(groupRow{automatic: true, referenced: true}, all)
	step = 0
	if chooseGroupMembers(opts, func(items []menuItem) int {
		step++
		if step == 1 {
			return 3
		}
		if !items[0].disabled {
			t.Fatal("empty referenced group")
		}
		return 0
	}, nil) != nil {
		t.Fatal("accepted empty group")
	}
}

func TestRouteMemberMoveMenu(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	tray.catalog = c
	tray.phase = trayIdle
	g := c.groups[0]
	g.members = []string{"p", "q", "direct"}
	all := []memberChoice{{"p", "Same East", 1}, {"q", "Hidden", 2}, {"direct", "Same West", 3}}
	if !groupMemberActions(false, false, true, 0, 1)[5].disabled {
		t.Fatal("single member")
	}
	step, checks := 0, 0
	move, ok := chooseMemberMove(c, g, all, 0, func(items []menuItem) int {
		step++
		if step == 1 {
			if !items[3].disabled {
				t.Fatal("same position enabled")
			}
			return 1
		}
		if step > 3 || len(items) != 4 || !strings.Contains(items[3].title, "第 3 条") {
			t.Fatal(items)
		}
		return 3
	}, func(string) string { return "same west" }, func(body string) bool {
		checks++
		if !strings.Contains(body, "固定出口不变") || !strings.Contains(body, "第 3 条之后") || !strings.Contains(body, "Same East") || !strings.Contains(body, "Same West") {
			t.Fatal(body)
		}
		return checks == 2
	})
	if !ok || move.op != "moveMember" || move.id != "g" || move.index != 0 || move.lineID != "p" || move.toIndex != 2 || move.toMember != "direct" {
		t.Fatal(move)
	}
	g.followed = true
	if _, ok = chooseMemberMove(c, g, all, 0, nil, nil, nil); ok {
		t.Fatal("followed group")
	}
	g.followed = false
	g.automatic = true
	for _, invalidate := range []func(){func() { tray.catalog.revision[0]++ }, func() { tray.phase = trayOnline }, func() { tray.quitting = true }} {
		tray.phase = trayIdle
		tray.catalog = c
		tray.quitting = false
		if _, ok = chooseMemberMove(c, g, all, 2, func([]menuItem) int { return 3 }, nil, func(body string) bool {
			if !strings.Contains(body, "保留自动选择") || !strings.Contains(body, "第 1 条之前") {
				t.Fatal(body)
			}
			invalidate()
			return true
		}); ok {
			t.Fatal("invalidated move")
		}
	}
}

func TestRouteGroupCopyForm(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	tray.phase = trayIdle
	tray.catalog = c
	g := c.groups[0]
	attempts, reports := 0, 0
	showGroupCopy(c, g, func(_ uintptr, title, hint string, fields []formField, action string) bool {
		if action != "复制" || strings.Contains(title+hint, "SENSITIVE") || !strings.Contains(hint, "默认测速地址") {
			t.Fatal("bad hint")
		}
		if attempts == 0 {
			if fields[0].Value != "group 副本" {
				t.Fatal("name")
			}
			fields[0].Value = "GROUP"
		} else {
			fields[0].Value = "New"
		}
		return true
	}, func(e catalogEdit) error {
		attempts++
		if e.op != "copyGroup" || e.id != "g" || attempts > 2 {
			t.Fatal("unexpected save")
		}
		if attempts == 1 {
			return errGroupCopyName
		}
		if e.name != "New" {
			t.Fatal("name not updated")
		}
		return nil
	}, func(error) { reports++ })
	if attempts != 2 || reports != 1 {
		t.Fatal(attempts, reports)
	}
	g.followed = true
	showGroupCopy(c, g, nil, nil, nil)
	g.followed = false
	tray.phase = trayOnline
	showGroupCopy(c, g, nil, nil, nil)
	tray.phase = trayIdle
	showGroupCopy(c, g, func(uintptr, string, string, []formField, string) bool { return false }, nil, nil)
	showGroupCopy(c, g, func(uintptr, string, string, []formField, string) bool { tray.catalog.revision[0]++; return true }, nil, func(e error) {
		if e != errChanged {
			t.Fatal(e)
		}
		reports++
	})
	if reports != 2 {
		t.Fatal("stale form")
	}
}

func TestGroupBrowserReviewWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := groupBrowserFixture(t)
	for _, mode := range []string{"auto", "fixed", "cancel", "stale", "online", "quit", "sample", "repeat", "same", "locked"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		tray.options.dir = ""
		g := c.groups[2]
		if mode == "repeat" {
			g = c.groups[1]
		}
		if mode == "locked" {
			tray.phase = trayOnline
		}
		steps, reviews, saves := 0, 0, 0
		browseGroup(c, g, -1, func(items []menuItem) int {
			steps++
			if steps == 2 {
				if items[0].disabled != (mode == "same") {
					t.Fatal(mode)
				}
				return 0
			}
			if steps != 1 || items[1].disabled != (mode == "repeat" || mode == "locked") {
				t.Fatal(mode)
			}
			switch mode {
			case "fixed":
				return len(items) - 1
			case "same":
				return len(items) - 2
			}
			return 1
		}, func(body string) bool {
			reviews++
			if !strings.Contains(body, "第 3 组") || strings.Contains(body, "SENSITIVE") {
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
		}, func(e catalogEdit) {
			saves++
			if e.id != "g" || e.op != "chooseMember" || (mode == "fixed" && e.lineID != "q") || (mode == "auto" && e.lineID != "") {
				t.Fatal(mode)
			}
		})
		wantReviews, wantSaves := 1, 0
		switch mode {
		case "same", "repeat", "locked":
			wantReviews = 0
		case "auto", "fixed":
			wantSaves = 1
		}
		if reviews != wantReviews || saves != wantSaves {
			t.Fatal(mode, reviews, saves)
		}
	}
}

func TestGroupBrowserReplacement(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := groupBrowserFixture(t)
	g := c.groups[1]
	available := c.memberChoices(g).available
	for _, mode := range []string{"save", "stale", "quit", "online", "cancel", "sample"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		tray.options.dir = ""
		step, reviews := 0, 0
		e, ok := chooseReplacement(c, g, 0, available, func(items []menuItem) int {
			step++
			if step == 1 {
				return 1
			}
			if step > 3 || len(items) != 4 || !strings.Contains(items[3].title, "River") {
				t.Fatal(mode, items)
			}
			if step == 3 && mode == "cancel" {
				return -1
			}
			return 3
		}, func(string) string { return "river" }, func(body string) bool {
			reviews++
			if !strings.Contains(body, "保留自动选择") || !strings.Contains(body, "River") || strings.Contains(body, "SENSITIVE") {
				t.Fatal(mode)
			}
			if reviews == 1 {
				return false
			}
			switch mode {
			case "stale":
				tray.catalog.revision[0]++
			case "quit":
				tray.quitting = true
			case "online":
				tray.phase = trayOnline
			case "sample":
				tray.options.dir = "synthetic"
			}
			return true
		})
		if ok != (mode == "save") || (ok && (e.id != "auto" || e.lineID != "p" || e.previousLineID != "q" || e.index != 0 || e.op != "replaceMember")) {
			t.Fatal(mode)
		}
	}
	tray.options.dir = ""
	if _, ok := chooseReplacement(c, c.groups[2], 0, available, nil, nil, nil); ok {
		t.Fatal("followed group")
	}
}

func TestGroupBrowserMemberCopyWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := groupBrowserFixture(t)
	for _, mode := range []string{"save", "stale", "quit", "cancel", "online", "sample"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.options.dir = ""
		tray.quitting = false
		step, reviews := 0, 0
		e, ok := chooseMemberTransfer(c, c.groups[2], false, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				if !items[5].disabled {
					t.Fatal("source editable")
				}
				return 1
			case 2:
				if len(items) != 4 || !strings.HasPrefix(items[3].title, "2.") {
					t.Fatal(items)
				}
				return 3
			case 3:
				return 6
			case 4:
				if len(items) != 9 || !items[8].disabled || !strings.Contains(items[8].title, "目标组已有") {
					t.Fatal(items)
				}
				return 3
			case 5:
				return 0
			case 6:
				if !items[2].checked || !items[7].checked {
					t.Fatal("lost selection")
				}
				if mode == "cancel" {
					return -1
				}
				return 0
			case 7:
				if mode == "cancel" {
					return -1
				}
			}
			t.Fatal(mode, step)
			return -1
		}, func(string) string { return "自动选择" }, nil, func(body string) bool {
			reviews++
			if !strings.Contains(body, "River") || !strings.Contains(body, "1 项重复") || strings.Contains(body, "SENSITIVE") {
				t.Fatal(body)
			}
			if reviews == 1 {
				return false
			}
			switch mode {
			case "stale":
				tray.catalog.revision[0]++
			case "quit":
				tray.quitting = true
			case "online":
				tray.phase = trayOnline
			case "sample":
				tray.options.dir = "synthetic"
			}
			return true
		})
		if ok != (mode == "save") || ok && (e.op != "addMembers" || e.id != "auto" || !slices.Equal(e.memberIDs, []string{"p"})) {
			t.Fatal(mode)
		}
	}
}

func TestGroupBrowserSelectionCopyWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c, err := projectLibrary(routeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"save", "stale", "online", "cancel", "formCancel", "sample", "quit"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		tray.options.dir = ""
		step, reviews, forms, saves, reports := 0, 0, 0, 0, 0
		showGroupSelection(c, c.groups[0], func(items []menuItem) int {
			step++
			switch step {
			case 1:
				return 1
			case 2:
				if len(items) != 8 || !strings.HasPrefix(items[7].title, "2.") {
					t.Fatal(items)
				}
				return 7
			case 3:
				return 0
			case 4:
				if !items[7].checked || !items[2].checked {
					t.Fatal("lost selection")
				}
				if mode == "cancel" {
					return -1
				}
				return 0
			}
			t.Fatal(mode)
			return -1
		}, func(string) string { return "vmess" }, func(body string) bool {
			reviews++
			if !strings.Contains(body, "未选原固定出口") || !strings.Contains(body, "vmess") || strings.Contains(body, "SENSITIVE") {
				t.Fatal(body)
			}
			if reviews == 1 {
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
		}, func(_ uintptr, title, hint string, fields []formField, action string) bool {
			forms++
			if !strings.Contains(hint, "vmess") || strings.Contains(title+hint, "SENSITIVE") || forms > 2 {
				t.Fatal(mode)
			}
			fields[0].Value = "New"
			return mode != "formCancel"
		}, func(e catalogEdit) error {
			saves++
			if e.id != "g" || e.op != "copyGroupSelection" || e.name != "New" || !slices.Equal(e.memberIDs, []string{"q"}) {
				t.Fatal(mode)
			}
			if saves == 1 {
				return errGroupCopyName
			}
			return nil
		}, func(error) { reports++ })
		if mode == "save" {
			if saves != 2 || reports != 1 {
				t.Fatal(mode)
			}
		} else if saves != 0 || (forms > 0 && mode != "formCancel") {
			t.Fatal(mode)
		}
	}
}

func TestGroupBrowserSceneOutletWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	for _, mode := range []string{"save", "locked", "empty", "cancel", "stale", "online", "quit", "sample", "same", "remote", "subscription"} {
		_, c := groupLocalSceneFixture(t)
		g := c.groups[2]
		tray.phase = trayIdle
		tray.quitting = false
		tray.options.dir = ""
		blocked := mode == "empty" || mode == "locked"
		switch mode {
		case "empty":
			g = c.groups[0]
		case "locked":
			tray.phase = trayOnline
		case "same":
			c.scenes[1].defaultID = g.id
		case "remote":
			c.mappings["b"] = mappingRow{remote: true}
		case "subscription":
			c.scenes[1].subscriptionDefault = true
		}
		tray.catalog = c
		restricted := mode == "same" || mode == "remote" || mode == "subscription"
		step, checks, saves := 0, 0, 0
		browseGroup(c, g, -1, func(items []menuItem) int {
			step++
			if step == 1 {
				if items[15].disabled != blocked || !strings.Contains(items[15].title, "场景默认出口") {
					t.Fatal(mode)
				}
				return 15
			}
			if step != 2 || !strings.Contains(items[0].title, "F3 第") || !items[4].disabled || items[5].disabled != restricted {
				t.Fatal(mode)
			}
			return 5
		}, func(body string) bool {
			checks++
			if !strings.Contains(body, "F5 第 3 组") || !strings.Contains(body, "River") || !strings.Contains(body, "F2 第 2 项") || strings.Contains(body, "SENSITIVE") {
				t.Fatal(body)
			}
			switch mode {
			case "stale":
				tray.catalog.revision[0]++
			case "online":
				tray.phase = trayOnline
			case "quit":
				tray.quitting = true
			case "sample":
				tray.options.dir = "test"
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if e.id != "b" || e.lineID != "g" || e.op != "defaultOutlet" || e.previousLineID != "direct" {
				t.Fatal(mode)
			}
		})
		wantChecks, wantSaves := 1, 0
		if blocked || restricted {
			wantChecks = 0
		}
		if mode == "save" {
			wantSaves = 1
		}
		if checks != wantChecks || saves != wantSaves {
			t.Fatal(mode, checks, saves)
		}
	}
}

func TestGroupBrowserMemberImpactWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	for _, mode := range []string{"fixed", "last", "removeMember", "replaceMember", "removeMembers", "cancel", "stale", "staleMenu", "staleCancel"} {
		c := memberImpactFixture(t)
		g := c.groups[0]
		if mode == "last" {
			g.members = g.members[:1]
		}
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		tray.options.dir = ""
		step, checks, saves := 0, 0, 0
		browseGroup(c, g, -1, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				switch mode {
				case "fixed", "replaceMember":
					return len(items) - 2
				case "removeMember", "last":
					return len(items) - 1
				default:
					return 11
				}
			case 2:
				switch mode {
				case "fixed", "last":
					if !items[3].disabled || !strings.Contains(items[3].title, "移除受限") || items[6].disabled {
						t.Fatal(mode)
					}
					return 3
				case "replaceMember":
					return 6
				case "staleMenu":
					tray.catalog.revision[0]++
				}
				return 3
			case 3:
				if mode == "replaceMember" {
					return 3
				}
				return 0
			case 4:
				if mode != "cancel" || !items[2].checked || !items[7].checked {
					t.Fatal(mode)
				}
				return -1
			case 5:
				if mode == "cancel" {
					return -1
				}
			}
			t.Fatal(mode, step)
			return -1
		}, func(body string) bool {
			checks++
			want := "固定出口不变"
			if mode == "replaceMember" {
				want = "固定出口将同步"
			}
			if !strings.Contains(body, want) || !strings.Contains(body, "F2 第 1 项") || strings.Contains(body, "SENSITIVE") {
				t.Fatal(mode, body)
			}
			if mode == "stale" || mode == "staleCancel" {
				tray.catalog.revision[0]++
			}
			return mode != "cancel" && mode != "staleCancel"
		}, func(e catalogEdit) {
			saves++
			if e.op != mode || e.id != "g" {
				t.Fatal(mode)
			}
			switch mode {
			case "replaceMember":
				if e.previousLineID != "p" || e.lineID != "direct" {
					t.Fatal(mode)
				}
			case "removeMember":
				if e.lineID != "q" {
					t.Fatal(mode)
				}
			case "removeMembers":
				if !slices.Equal(e.memberIDs, []string{"q"}) {
					t.Fatal(mode)
				}
			}
		})
		wantChecks, wantSaves := 1, 0
		switch mode {
		case "fixed", "last", "staleMenu":
			wantChecks = 0
		case "removeMember", "replaceMember", "removeMembers":
			wantSaves = 1
		}
		if checks != wantChecks || saves != wantSaves {
			t.Fatal(mode, checks, saves)
		}
	}
}

func TestGroupBrowserSceneLinksWindows(t *testing.T) {
	saved := tray
	defer func() { tray = saved }()
	c := groupLinksFixture(t)
	for _, mode := range []string{"default", "mapping", "online", "stale", "quit", "phase", "sample", "back", "empty"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.options.dir = ""
		tray.quitting = false
		if mode == "online" {
			tray.phase = trayOnline
		}
		g := c.groups[0]
		if mode == "empty" {
			g.id = "absent"
		}
		step := 0
		use := browseGroup(c, g, -1, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				if items[16].disabled || !strings.Contains(items[16].title, "全部关联场景") {
					t.Fatal(mode)
				}
				return 16
			case 2:
				if !strings.Contains(items[0].title, "含父组") {
					t.Fatal(mode)
				}
				if mode == "empty" {
					if len(items) != 3 || !items[2].disabled || items[2].title != "暂无关联场景" {
						t.Fatal(items)
					}
					return 1
				}
				if len(items) != 13 || !items[6].checked || items[12].checked || !strings.Contains(items[6].title, "映射 3") {
					t.Fatal(mode, items)
				}
				switch mode {
				case "default":
					return 12
				case "back":
					return 1
				case "stale":
					tray.catalog.revision[0]++
				case "quit":
					tray.quitting = true
				case "phase":
					tray.phase = trayOnline
				case "sample":
					tray.options.dir = "synthetic"
				}
				return 6
			case 3:
				if mode == "back" || mode == "empty" {
					return -1
				}
			}
			t.Fatal(mode, step)
			return -1
		}, func(string) bool { t.Fatal("unexpected confirmation"); return false }, func(catalogEdit) { t.Fatal("unexpected edit") })
		switch mode {
		case "default":
			if use.owner != "e" || use.kind != "default" || use.index != -1 {
				t.Fatal(use)
			}
		case "mapping", "online":
			if use.owner != "last" || use.kind != "mapping" || use.index != 2 {
				t.Fatal(use)
			}
		default:
			if use.kind != "" {
				t.Fatal(mode, use)
			}
		}
	}
	tray.catalog = c
	tray.quitting = false
	tray.phase = trayIdle
	tray.options.dir = ""
	step := 0
	use := browseReferences(c, "Group", "Empty", c.groupSceneUses("g"), func(items []menuItem) int {
		step++
		if step == 1 {
			return 2
		}
		if step != 2 || len(items) != 5 || !items[4].checked {
			t.Fatal(items)
		}
		return 4
	}, func(string) string { return "river west 未选" })
	if use.index != 2 || use.owner != "last" {
		t.Fatal(use)
	}
}

func TestGroupBrowserAppendReviewWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	for _, mode := range []string{"save", "decline", "cancel", "locked", "subscription", "phase", "stale", "staleMenu", "sample", "quit"} {
		c := groupBrowserFixture(t)
		g := c.groups[0]
		tray.catalog = c
		tray.quitting = false
		tray.phase = trayIdle
		tray.options.dir = ""
		if mode == "locked" {
			tray.phase = trayOnline
		}
		if mode == "subscription" {
			g = c.groups[2]
		}
		blocked := mode == "locked" || mode == "subscription"
		step, checks, saves := 0, 0, 0
		browseGroup(c, g, -1, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				if items[3].disabled != blocked || !strings.Contains(items[3].title, "添加线路或组") {
					t.Fatal(mode)
				}
				return 3
			case 2, 3:
				needle := "vmess"
				if step == 3 {
					needle = "River"
				}
				for i, item := range items {
					if i >= 7 && !item.disabled && strings.Contains(item.title, needle) {
						return i
					}
				}
			case 4:
				if mode == "staleMenu" {
					tray.catalog.revision[0]++
				}
				return 0
			case 5:
				if !items[2].checked || len(items) != 9 || !items[7].checked || !items[8].checked {
					t.Fatal(items)
				}
				if mode == "cancel" {
					return 5
				}
				return 0
			case 6:
				if mode == "cancel" {
					return -1
				}
			}
			t.Fatal(mode, step)
			return -1
		}, func(body string) bool {
			checks++
			if !strings.Contains(body, "F5 第 1 组") || !strings.Contains(body, "合计 2 项") || !strings.Contains(body, "没有场景") || !strings.Contains(body, "首个新成员") || strings.Index(body, "River") > strings.Index(body, "vmess") || strings.Contains(body, "SENSITIVE") {
				t.Fatal(mode, body)
			}
			switch mode {
			case "decline", "cancel":
				return checks > 1
			case "phase":
				tray.phase = trayOnline
			case "quit":
				tray.quitting = true
			case "sample":
				tray.options.dir = "synthetic"
			case "stale":
				tray.catalog.revision[0]++
			}
			return true
		}, func(e catalogEdit) {
			saves++
			if e.op != "addMembers" || e.id != "draft" || !slices.Equal(e.memberIDs, []string{"p", "q"}) {
				t.Fatal(mode)
			}
		})
		wantChecks, wantSaves := 1, 0
		if blocked || mode == "staleMenu" {
			wantChecks = 0
		}
		if mode == "decline" {
			wantChecks = 2
		}
		if mode == "save" || mode == "decline" {
			wantSaves = 1
		}
		if checks != wantChecks || saves != wantSaves {
			t.Fatal(mode, checks, saves)
		}
	}
}

func TestGroupBrowserTransferWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	_, c := transferFixture(t)
	for _, mode := range []string{"save", "cancel", "stale", "online", "quit", "sample", "locked", "followed"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		tray.options.dir = ""
		g := c.groups[0]
		if mode == "locked" {
			tray.phase = trayOnline
		}
		if mode == "followed" {
			g.followed = true
		}
		step, checks, saves := 0, 0, 0
		browseGroup(c, g, -1, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				if items[17].disabled != (mode == "locked" || mode == "followed") {
					t.Fatal(mode)
				}
				return 17
			case 2:
				if !items[3].disabled || items[4].disabled {
					t.Fatal(items)
				}
				return 4
			case 3:
				return 3
			case 4:
				if !strings.Contains(items[0].title, "移动 2 项") {
					t.Fatal(items)
				}
				return 0
			case 5:
				if !items[2].checked {
					t.Fatal(items)
				}
				return 5
			case 6:
				return -1
			}
			t.Fatal(mode, step)
			return -1
		}, func(body string) bool {
			checks++
			if !strings.Contains(body, "确认同时保存两组") || strings.Contains(body, "SENSITIVE") {
				t.Fatal(body)
			}
			switch mode {
			case "stale":
				tray.catalog.revision[0]++
			case "online":
				tray.phase = trayOnline
			case "sample":
				tray.options.dir = "synthetic"
			case "quit":
				tray.quitting = true
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if e.op != "transferMembers" || e.id != "src" || e.targetGroupID != "empty" || !slices.Equal(e.memberIDs, []string{"q", "p"}) {
				t.Fatal(mode)
			}
		})
		wantChecks, wantSaves := 1, 0
		if mode == "locked" || mode == "followed" {
			wantChecks = 0
		}
		if mode == "save" {
			wantSaves = 1
		}
		if checks != wantChecks || saves != wantSaves {
			t.Fatal(mode, checks, saves)
		}
	}
}

func TestGroupBrowserReorderWindows(t *testing.T) {
	old := tray
	defer func() { tray = old }()
	_, c := transferFixture(t)
	for _, mode := range []string{"before", "end", "cancel", "back", "stale", "phase", "quit", "sample", "followed", "locked"} {
		tray.catalog = c
		tray.phase = trayIdle
		tray.quitting = false
		tray.options.dir = ""
		g := c.groups[0]
		if mode == "locked" {
			tray.phase = trayOnline
		}
		if mode == "followed" {
			g.followed = true
		}
		step, checks, saves := 0, 0, 0
		browseGroup(c, g, -1, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				if items[18].disabled != (mode == "locked" || mode == "followed") {
					t.Fatal(mode)
				}
				return 18
			case 2:
				return 9
			case 3:
				return 7
			case 4:
				return 0
			case 5:
				if len(items) != 6 || items[5].disabled || !strings.Contains(items[5].title, "原第 2 项") {
					t.Fatal(items)
				}
				if mode == "back" {
					return 4
				}
				if mode == "end" {
					return 3
				}
				return 5
			case 6:
				if !items[2].checked || !items[7].checked || !items[8].checked {
					t.Fatal(items)
				}
				return 5
			}
			t.Fatal(step)
			return -1
		}, func(body string) bool {
			checks++
			if !strings.Contains(body, "固定出口不变") || strings.Contains(body, "SENSITIVE") {
				t.Fatal(body)
			}
			switch mode {
			case "stale":
				tray.catalog.revision[0]++
			case "phase":
				tray.phase = trayOnline
			case "quit":
				tray.quitting = true
			case "sample":
				tray.options.dir = "synthetic"
			}
			return mode != "cancel"
		}, func(e catalogEdit) {
			saves++
			if e.op != "moveMembers" || e.id != "src" || !slices.Equal(e.memberIDs, []string{"direct", "p"}) || mode == "before" && e.toMember != "q" || mode == "end" && e.toIndex != -1 {
				t.Fatal(mode)
			}
		})
		wantChecks, wantSaves := 1, 0
		switch mode {
		case "before", "end":
			wantSaves = 1
		case "back", "followed", "locked":
			wantChecks = 0
		}
		if checks != wantChecks || saves != wantSaves {
			t.Fatal(mode, checks, saves)
		}
	}
}
