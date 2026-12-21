package main

import (
	"slices"
	"strings"
	"testing"
)

func TestSceneItemsLayout(t *testing.T) {
	if got := sceneItems(3, -1, 4, 4); len(got) != 3 || got[2] != (sceneItem{2, sceneHeaderItem, 0}) {
		t.Fatal("collapsed rows", got)
	}
	got := sceneItems(3, 1, 2, 3)
	var kinds []sceneItemKind
	for _, it := range got {
		if it.kind != sceneHeaderItem && it.row != 1 {
			t.Fatal("body item outside the expanded card", it)
		}
		kinds = append(kinds, it.kind)
	}
	want := []sceneItemKind{sceneHeaderItem, sceneHeaderItem, sceneNameItem, sceneWifiItem, sceneSSIDItem, sceneSSIDItem, sceneSSIDAddItem,
		sceneMatchItem, sceneBindingItem, sceneBindingItem, sceneBindingItem, sceneOtherItem, sceneAddRuleItem, sceneFooterItem, sceneHeaderItem}
	if !slices.Equal(kinds, want) || got[5].index != 1 || got[10].index != 2 {
		t.Fatal("expanded order", got)
	}
	for k := sceneHeaderItem; k <= sceneFooterItem; k++ {
		for _, note := range []bool{false, true} {
			// A listbox item is at most 255 pixels, also at 200%.
			if h := sceneItemHeight(k, note); h <= 0 || h*2 > 255 {
				t.Fatal("height", k, h)
			}
		}
	}
	if sceneItemHeight(sceneFooterItem, true) <= sceneItemHeight(sceneFooterItem, false) {
		t.Fatal("footer note needs room")
	}
}

func TestSceneHeadLayout(t *testing.T) {
	for _, u := range []float64{1, 1.5, 2} {
		for _, w := range []int32{360, 528, 800} {
			width := int32(float64(w) * u)
			for _, name := range []int32{0, 100, 1000} {
				l := layoutSceneHead(width, u, int32(float64(name)*u), int32(50*u))
				order := [][2]int32{l.chevron, l.copy, l.icon, l.name, l.rules, l.chips, l.trash}
				for i, c := range order {
					if c[0] > c[1] || c[0] < 0 || c[1] > width {
						t.Fatal("column", i, c, u, w)
					}
					if i > 0 && c[0] < order[i-1][1] {
						t.Fatal("overlap", i, u, w, name)
					}
				}
				if got := l.name[1] - l.name[0]; got < int32(72*u)-1 && l.name[1] < l.trash[0] || got > int32(148*u)+1 {
					t.Fatal("name width", got, u)
				}
			}
		}
	}
	// Short names keep their width; the widest shrink first, never below 48.
	w := sceneChipWidths([]int32{40, 60, 300, 200}, 300, 1)
	if w[0] != 48 || w[1] != 60 || w[2] != w[3] || w[2] > 148 {
		t.Fatal("compression", w)
	}
	var sum int32
	for _, v := range w {
		sum += v
	}
	if sum+12 > 300 {
		t.Fatal("over budget", w)
	}
	if w := sceneChipWidths([]int32{60, 70}, 400, 1); !slices.Equal(w, []int32{60, 70}) {
		t.Fatal("natural widths", w)
	}
	if w := sceneChipWidths([]int32{200, 200, 200}, 50, 1); !slices.Equal(w, []int32{48, 48, 48}) {
		t.Fatal("minimum widths", w)
	}
}

func TestSceneHitTesting(t *testing.T) {
	mid := func(c [2]int32) int32 { return (c[0] + c[1]) / 2 }
	v := sceneCardHead{id: "a", expandable: true, showTrash: true}
	for _, u := range []float64{1, 1.25, 2} {
		width := int32(560 * u)
		h := layoutSceneHead(width, u, 0, 0)
		for x, want := range map[int32]scenePart{mid(h.chevron): scenePartToggle, mid(h.copy): scenePartCopy, mid(h.name): scenePartToggle, mid(h.chips): scenePartToggle, mid(h.trash): scenePartTrash} {
			if got := sceneHeadPart(h, x, v); got != want {
				t.Fatal("header", x, got, want, u)
			}
		}
		if sceneHeadPart(h, mid(h.trash), sceneCardHead{expandable: true}) != scenePartToggle {
			t.Fatal("hidden trash still hit")
		}
		b := layoutSceneBody(width, u)
		for _, c := range []struct {
			kind sceneItemKind
			x    int32
			want scenePart
		}{
			{sceneNameItem, mid(b.iconButton), scenePartIcon}, {sceneNameItem, mid(b.field), scenePartNone},
			{sceneWifiItem, mid(b.link), scenePartLink}, {sceneWifiItem, mid(b.wifi), scenePartNone},
			{sceneSSIDItem, mid(b.chipRemove), scenePartRemoveSSID}, {sceneSSIDItem, b.chip[0] + 10, scenePartNone},
			{sceneSSIDAddItem, mid(b.ssidAdd), scenePartAddSSID}, {sceneSSIDAddItem, mid(b.ssidField), scenePartNone},
			{sceneBindingItem, mid(b.handle), scenePartHandle}, {sceneBindingItem, mid(b.rule), scenePartNone},
			{sceneBindingItem, mid(b.picker), scenePartPicker}, {sceneBindingItem, mid(b.remove), scenePartRemove},
			{sceneOtherItem, mid(b.picker), scenePartPicker}, {sceneOtherItem, mid(b.remove), scenePartNone},
			{sceneAddRuleItem, mid(b.addRule), scenePartAddRule}, {sceneMatchItem, mid(b.picker), scenePartNone},
		} {
			if got := sceneBodyPart(c.kind, b, c.x); got != c.want {
				t.Fatal("body", c.kind, got, c.want, u)
			}
		}
		for i, c := range [][2]int32{b.handle, b.rule, b.picker, b.remove} {
			if c[0] >= c[1] || i > 0 && c[0] < [][2]int32{b.handle, b.rule, b.picker}[i-1][1] {
				t.Fatal("binding columns", i, u)
			}
		}
		if b.field[1] > b.iconButton[0] || b.ssidField[1] > b.ssidAdd[0] {
			t.Fatal("field overlaps its button")
		}
	}
}

func sceneCardFixture(t *testing.T) (string, catalog) {
	t.Helper()
	lib := routeFixture(t)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	return lib, c
}

// sceneCardApply runs an edit through editLibrary and projects the result.
func sceneCardApply(t *testing.T, lib string, e catalogEdit, ok bool) (string, catalog) {
	t.Helper()
	if !ok {
		t.Fatal("no edit", e.op)
	}
	lib = editTestApply(t, lib, e)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	return lib, c
}

func TestSceneCardHeader(t *testing.T) {
	_, c := sceneCardFixture(t)
	rows := c.settingsRows(settingsScenes)
	a, ok := c.sceneCardHead(rows[0], true, nil)
	b, ok2 := c.sceneCardHead(rows[1], true, []string{"sample"})
	if !ok || !ok2 || !a.active || b.active || a.rules != "无规则" || b.rules != "1 条规则" || !slices.Equal(b.ssids, []string{"sample"}) {
		t.Fatal("headers", a, b)
	}
	// The current scene cannot be deleted; both can be copied.
	if a.canTrash || !b.canTrash || !a.canCopy || !a.showTrash || !a.editable {
		t.Fatal("actions", a, b)
	}
	if v, _ := c.sceneCardHead(rows[1], false, nil); v.canCopy || v.canTrash || v.editable {
		t.Fatal("read-only session", v)
	}
	if _, ok := c.sceneCardHead(memberChoice{id: "b", ordinal: 1}, true, nil); ok {
		t.Fatal("stale row accepted")
	}
	if text, _ := c.sceneNote("b", false, "", ""); text != "连接期间只读" {
		t.Fatal(text)
	}
	if text, danger := c.sceneNote("b", true, "boom", "info"); text != "boom" || !danger {
		t.Fatal(text)
	}
	if text, danger := c.sceneNote("b", true, "", "未读到 Wi-Fi"); text != "未读到 Wi-Fi" || danger {
		t.Fatal(text)
	}
	if text, _ := c.sceneNote("b", true, "", ""); text != "" {
		t.Fatal(text)
	}
}

func TestSceneCardEditsUseModel(t *testing.T) {
	lib, c := sceneCardFixture(t)
	p, err := c.policy(lib)
	if err != nil {
		t.Fatal(err)
	}
	m := sceneMatchesOf(p)
	if !slices.Equal(m.ssids["b"], []string{"sample"}) {
		t.Fatal("matches", m)
	}

	// Wi-Fi names: empty, duplicate in another scene, no-op, add, remove.
	if _, _, err := c.sceneSSIDEdit(m, "a", "  ", true); err != errEmptySSID {
		t.Fatal("empty SSID", err)
	}
	if _, _, err := c.sceneSSIDEdit(m, "a", "sample", true); err == nil || !strings.Contains(err.Error(), "「B」") {
		t.Fatal("SSID owned by another scene", err)
	}
	if _, ok, err := c.sceneSSIDEdit(m, "b", " sample ", true); ok || err != nil {
		t.Fatal("unchanged SSID")
	}
	e, ok, err := c.sceneSSIDEdit(m, "b", "Office 5G", true)
	if err != nil {
		t.Fatal(err)
	}
	lib, c = sceneCardApply(t, lib, e, ok)
	if got := editTestProfile(t, lib).Scenarios[1].MatchSSIDs; !slices.Equal(got, []string{"sample", "Office 5G"}) {
		t.Fatal("added SSID", got)
	}
	p, _ = c.policy(lib)
	m = sceneMatchesOf(p)
	e, ok, _ = c.sceneSSIDEdit(m, "b", "sample", false)
	lib, c = sceneCardApply(t, lib, e, ok)
	if got := editTestProfile(t, lib).Scenarios[1].MatchSSIDs; !slices.Equal(got, []string{"Office 5G"}) {
		t.Fatal("removed SSID", got)
	}

	// Name and icon keep the default line.
	if _, changed := sceneNameEdit(c.scene("b"), " B "); changed {
		t.Fatal("unchanged name saved")
	}
	e, ok = sceneNameEdit(c.scene("b"), "Office")
	lib, c = sceneCardApply(t, lib, e, ok)
	if sc := c.scene("b"); sc.name != "Office" || sc.defaultID != "direct" {
		t.Fatal("rename", sc)
	}
	items, keys := sceneIconMenu(c.scene("b"))
	if len(items) != len(keys) || !items[len(items)-1].checked {
		t.Fatal("unknown saved icon must stay selected", items[len(items)-1])
	}
	if _, ok := sceneIconPick(c.scene("b"), keys, len(keys)-1); ok {
		t.Fatal("unchanged icon saved")
	}
	home := slices.Index(keys, "home")
	e, ok = sceneIconPick(c.scene("b"), keys, home)
	lib, c = sceneCardApply(t, lib, e, ok)
	if c.scene("b").icon != "home" || c.scene("b").name != "Office" {
		t.Fatal("icon", c.scene("b"))
	}

	// 其他流量 offers groups first, then lines, with latency.
	items, ids := c.sceneOutletMenu("direct", func(id string) string {
		if id == "p" {
			return "417 ms"
		}
		return ""
	})
	if items[0].title != "线路组" || !items[0].disabled || ids[1] != "g" || !slices.Contains(ids, "p") || slices.Contains(ids, "off") {
		t.Fatal("outlet menu", items, ids)
	}
	if i := slices.Index(ids, "p"); items[i].title != "p · 417 ms" && !strings.HasSuffix(items[i].title, " · 417 ms") {
		t.Fatal("latency", items[i])
	}
	if i := slices.Index(ids, "direct"); !items[i].checked {
		t.Fatal("current outlet unchecked")
	}
	if _, ok := c.sceneDefaultEdit("b", "direct"); ok {
		t.Fatal("unchanged default saved")
	}
	e, ok = c.sceneDefaultEdit("b", "g")
	lib, c = sceneCardApply(t, lib, e, ok)
	if c.scene("b").defaultID != "g" {
		t.Fatal("default outlet")
	}

	// 添加规则 lists unbound rules; the disabled one is shown but not offered.
	items, ids = c.sceneRuleMenu("b")
	if len(items) != 2 || slices.Contains(ids, "r") || items[0].disabled {
		t.Fatal("rule menu", items, ids)
	}
	for _, id := range []string{"one", "two"} {
		e, ok = c.sceneAddBinding("b", id)
		lib, c = sceneCardApply(t, lib, e, ok)
	}
	if items, ids := c.sceneRuleMenu("b"); len(items) != 1 || ids[0] != "" || !items[0].disabled {
		t.Fatal("no rule left", items)
	}
	bindings := func() []string {
		var out []string
		for _, b := range c.mappings["b"].bindings {
			out = append(out, b.rule)
		}
		return out
	}
	if !slices.Equal(bindings(), []string{"r", "one", "two"}) || c.mappings["b"].bindings[1].line != "direct" {
		t.Fatal("added bindings", c.mappings["b"])
	}

	// Picker, ≡ menu and ⊖.
	e, ok = c.sceneBindingLine("b", 1, "p")
	lib, c = sceneCardApply(t, lib, e, ok)
	if c.mappings["b"].bindings[1].line != "p" {
		t.Fatal("binding line")
	}
	if menu := c.sceneMoveMenu("b", 0); !menu[0].disabled || menu[1].disabled || !menu[3].disabled || menu[4].disabled || menu[2].title != "" {
		t.Fatal("move menu", menu)
	}
	for _, step := range []struct {
		index, choice int
		want          []string
	}{
		{0, 1, []string{"one", "r", "two"}},
		{2, 0, []string{"one", "two", "r"}},
		{0, 4, []string{"two", "r", "one"}},
		{2, 3, []string{"one", "two", "r"}},
	} {
		e, ok = c.sceneBindingMove("b", step.index, step.choice)
		lib, c = sceneCardApply(t, lib, e, ok)
		if !slices.Equal(bindings(), step.want) {
			t.Fatal("move", step, bindings())
		}
	}
	if _, ok := c.sceneBindingMove("b", 0, 0); ok {
		t.Fatal("moved the first binding up")
	}
	if _, ok := c.sceneBindingMove("b", 0, 2); ok {
		t.Fatal("separator accepted")
	}
	e, ok = c.sceneBindingRemoval("b", 1)
	lib, c = sceneCardApply(t, lib, e, ok)
	if !slices.Equal(bindings(), []string{"one", "r"}) {
		t.Fatal("remove", bindings())
	}
	if c.sceneRuleName("missing") != "（已删除）" || c.sceneRuleName("one") == "" {
		t.Fatal("rule names")
	}

	// 复制 and 添加场景 save at once under unique names.
	if name := c.sceneCopyName("Office"); name != "Office 副本" {
		t.Fatal(name)
	}
	before := sceneIDs(c)
	lib, c = sceneCardApply(t, lib, catalogEdit{op: "copyScene", id: "b", name: c.sceneCopyName("Office")}, true)
	copied := newSceneID(before, c)
	if sc := c.scene(copied); sc.name != "Office 副本" || len(c.mappings[copied].bindings) != 2 {
		t.Fatal("copy", sc)
	}
	if name := c.sceneCopyName("Office"); name != "Office 副本 2" {
		t.Fatal(name)
	}
	e, ok = c.sceneBlank()
	if !e.keepSelection || e.lineID != "direct" || e.name != "新场景" {
		t.Fatal("blank scene", e)
	}
	before = sceneIDs(c)
	lib, c = sceneCardApply(t, lib, e, ok)
	added := newSceneID(before, c)
	if sc := c.scene(added); sc.name != "新场景" || sc.defaultID != "direct" || c.active != "a" {
		t.Fatal("added scene", sc, c.active)
	}
	if e, _ := c.sceneBlank(); e.name != "新场景 2" {
		t.Fatal(e.name)
	}
	if !strings.Contains(lib, `"futureRoot":9007199254740993`) {
		t.Fatal("lost unknown library fields")
	}
}

// Subscription scenes and imported interleaved orders stay read-only where
// the model is.
func TestSceneCardLocks(t *testing.T) {
	_, c := sceneCardFixture(t)
	m := c.mappings["b"]
	m.remote = true
	c.mappings["b"] = m
	if _, ok := c.sceneBindingLine("b", 0, "direct"); ok {
		t.Fatal("remote binding")
	}
	if _, ok := c.sceneDefaultEdit("b", "g"); ok {
		t.Fatal("remote default")
	}
	if text, _ := c.sceneNote("b", true, "", ""); text != "订阅场景不可修改" {
		t.Fatal(text)
	}
	if v, _ := c.sceneCardHead(c.settingsRows(settingsScenes)[1], true, nil); v.editable || v.showTrash || v.canCopy {
		t.Fatal("remote header", v)
	}
	m.remote, m.interleaved = false, true
	c.mappings["b"] = m
	if _, ok := c.sceneBindingLine("b", 0, "direct"); !ok {
		t.Fatal("interleaved scenes still change outlets")
	}
	if _, ok := c.sceneBindingRemoval("b", 0); ok {
		t.Fatal("interleaved removal")
	}
	if _, ok := c.sceneAddBinding("b", "one"); ok {
		t.Fatal("interleaved append")
	}
	for _, item := range c.sceneMoveMenu("b", 0) {
		if item.title != "" && !item.disabled {
			t.Fatal("interleaved move", item)
		}
	}
	if text, _ := c.sceneNote("b", true, "", ""); text != "沿用原配置的匹配顺序" {
		t.Fatal(text)
	}
}

func TestSceneWifiLinkAndLatency(t *testing.T) {
	if text, a := sceneWifiLink("Office", false); text != "使用当前：Office" || a != sceneWifiUse {
		t.Fatal(text)
	}
	if _, a := sceneWifiLink("", true); a != sceneWifiLocation {
		t.Fatal("denied")
	}
	if _, a := sceneWifiLink("", false); a != sceneWifiRead {
		t.Fatal("unknown")
	}
	for text, want := range map[string]bool{"失败": true, "超时": true, "417 ms": false, "测速中…": false, "": false} {
		if latencyFailed(text) != want {
			t.Fatal(text)
		}
	}
}

func TestSceneCardsTranslated(t *testing.T) {
	withLanguage(t, langEnglish)
	_, c := sceneCardFixture(t)
	assertEnglish(t, "scene card", "名称", "Wi-Fi 自动切换", "添加 SSID", "匹配条件", "线路或组", "其他流量", "添加规则", "选择出口",
		"订阅出口（只读）", sceneRulesLabel(0), sceneRulesLabel(3), errEmptySSID.Error(), "未读到 Wi-Fi")
	for _, a := range []string{"", "Office"} {
		for _, denied := range []bool{false, true} {
			text, _ := sceneWifiLink(a, denied)
			assertEnglish(t, "wifi link", text)
		}
	}
	for _, id := range []string{"a", "b"} {
		for _, editable := range []bool{false, true} {
			text, _ := c.sceneNote(id, editable, "", "")
			assertEnglish(t, "note", text)
		}
	}
	m := c.mappings["b"]
	m.remote = true
	c.mappings["b"] = m
	text, _ := c.sceneNote("b", true, "", "")
	m.remote, m.interleaved = false, true
	c.mappings["b"] = m
	order, _ := c.sceneNote("b", true, "", "")
	assertEnglish(t, "locks", text, order, c.sceneRuleName("missing"))
	for _, item := range c.sceneMoveMenu("b", 0) {
		assertEnglish(t, "move menu", item.title)
	}
	items, _ := sceneIconMenu(c.scene("a"))
	for _, item := range items {
		assertEnglish(t, "icon menu", item.title)
	}
	items, _ = c.sceneOutletMenu("direct", func(string) string { return "" })
	for _, item := range items {
		if item.disabled {
			assertEnglish(t, "outlet menu", item.title)
		}
	}
	var empty catalog
	items, _ = empty.sceneRuleMenu("a")
	assertEnglish(t, "rule menu", items[0].title)
	if _, _, err := c.sceneSSIDEdit(sceneMatches{ssids: map[string][]string{"b": {"x"}}}, "a", "x", true); err == nil {
		t.Fatal("conflict")
	} else {
		assertEnglish(t, "conflict", err.Error())
	}
}
