package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

// Settings → 场景 cards, as on the Mac: a collapsed header per scene and one
// expanded card at a time, edited in place. Every edit is an existing
// catalogEdit and is saved at once. Everything here is platform-neutral;
// the Win32 side only paints, hosts two edit controls and opens menus.

type sceneItemKind uint8

const (
	sceneHeaderItem  sceneItemKind = iota
	sceneNameItem                  // 名称 field and the icon button
	sceneWifiItem                  // Wi-Fi 自动切换 and 使用当前
	sceneSSIDItem                  // one saved Wi-Fi name, by index
	sceneSSIDAddItem               // 添加 SSID field and ⊕
	sceneMatchItem                 // divider and the 匹配条件 | 线路或组 header
	sceneBindingItem               // one rule binding, by index
	sceneOtherItem                 // divider and 其他流量
	sceneAddRuleItem               // 添加规则 menu
	sceneFooterItem                // error or read-only note
)

// One listbox item of the 场景 page. Listbox items cannot exceed 255
// pixels, so an expanded card spans one item per row.
type sceneItem struct {
	row   int // index into the visible rows
	kind  sceneItemKind
	index int // SSID or binding index, else 0
}

// sceneItems lays out the visible rows; expanded is a row index or -1.
func sceneItems(rows, expanded, ssids, bindings int) []sceneItem {
	items := make([]sceneItem, 0, rows+ssids+bindings+8)
	for i := range rows {
		items = append(items, sceneItem{i, sceneHeaderItem, 0})
		if i != expanded {
			continue
		}
		items = append(items, sceneItem{i, sceneNameItem, 0}, sceneItem{i, sceneWifiItem, 0})
		for j := range ssids {
			items = append(items, sceneItem{i, sceneSSIDItem, j})
		}
		items = append(items, sceneItem{i, sceneSSIDAddItem, 0}, sceneItem{i, sceneMatchItem, 0})
		for j := range bindings {
			items = append(items, sceneItem{i, sceneBindingItem, j})
		}
		items = append(items, sceneItem{i, sceneOtherItem, 0}, sceneItem{i, sceneAddRuleItem, 0}, sceneItem{i, sceneFooterItem, 0})
	}
	return items
}

// Item heights in 1/96 inch: 54 for a header as on the other pages. The
// footer only pads the card unless it has a note.
func sceneItemHeight(kind sceneItemKind, note bool) int {
	switch kind {
	case sceneHeaderItem:
		return 54
	case sceneNameItem:
		return 40
	case sceneWifiItem, sceneMatchItem:
		return 30
	case sceneSSIDItem:
		return 31
	case sceneSSIDAddItem:
		return 38
	case sceneBindingItem, sceneOtherItem:
		return 42
	case sceneAddRuleItem:
		return 32
	}
	if note {
		return 34
	}
	return 12
}

// The collapsed header, left to right: chevron, copy, icon, name, rule
// count, Wi-Fi names and trash, as on the Mac. The active scene has an
// accent bar.
type sceneCardHead struct {
	id, name, rules      string
	ssids                []string
	glyph                rune
	active, remote       bool
	canCopy              bool
	showTrash, canTrash  bool
	editable, expandable bool
}

func sceneRulesLabel(n int) string {
	if n == 0 {
		return "无规则"
	}
	return tr(fmt.Sprintf("%d 条规则", n), fmt.Sprintf("%d rules", n))
}

// editable means the session allows configuration edits.
func (c catalog) sceneCardHead(row memberChoice, editable bool, ssids []string) (sceneCardHead, bool) {
	if _, ok := c.settingsSelection(settingsScenes, row, editable); !ok {
		return sceneCardHead{}, false
	}
	sc := c.scenes[row.ordinal-1]
	m := c.mappings[sc.id]
	v := sceneCardHead{id: sc.id, name: sc.name, rules: sceneRulesLabel(sc.bindings), ssids: ssids, glyph: sc.sceneIcon().glyph, active: sc.id == c.active, remote: m.remote, expandable: true}
	if v.name == "" {
		v.name = settingsPages[settingsScenes].title + fmt.Sprint(" ", row.ordinal)
	}
	v.editable = editable && !m.remote
	v.canCopy = editable && c.sceneAllowed("copy", sc.id)
	v.showTrash = !m.remote
	v.canTrash = editable && c.sceneAllowed("remove", sc.id)
	return v, true
}

// Header columns in 1/96 inch from the card edges. nameWidth and
// rulesWidth are the measured text widths; the name takes 72 to 148 like
// the Mac and the Wi-Fi names share what is left.
type sceneHeadLayout struct {
	chevron, copy, icon, name, rules, chips, trash [2]int32
}

func layoutSceneHead(width int32, u float64, nameWidth, rulesWidth int32) sceneHeadLayout {
	at := func(v float64) int32 { return int32(v*u + .5) }
	var l sceneHeadLayout
	l.chevron = [2]int32{at(12), at(32)}
	l.copy = [2]int32{at(34), at(58)}
	l.icon = [2]int32{at(60), at(84)}
	l.trash = [2]int32{width - at(38), width - at(10)}
	nameWidth = min(max(nameWidth, at(72)), at(148))
	l.name = [2]int32{at(88), min(at(88)+nameWidth, l.trash[0])}
	l.rules = [2]int32{l.name[1] + at(7), min(l.name[1]+at(7)+max(rulesWidth, 0), l.trash[0])}
	l.chips = [2]int32{min(l.rules[1]+at(7), l.trash[0]), max(l.trash[0]-at(8), min(l.rules[1]+at(7), l.trash[0]))}
	return l
}

// sceneChipWidths sizes the Wi-Fi capsules from their natural widths, like
// the Mac ScenarioSSIDCapsuleLayout: each is 48 to 148 wide and the widest
// shrink first. Capsules past the available width are clipped by the caller.
func sceneChipWidths(natural []int32, avail int32, u float64) []int32 {
	if len(natural) == 0 {
		return nil
	}
	lo, hi, gap := int32(48*u+.5), int32(148*u+.5), int32(4*u+.5)
	widths := make([]int32, len(natural))
	var total, widest int32
	for i, w := range natural {
		widths[i] = min(hi, max(lo, w))
		total += widths[i]
		widest = max(widest, widths[i])
	}
	budget := max(0, avail-gap*int32(len(widths)-1))
	if total <= budget {
		return widths
	}
	if budget <= lo*int32(len(widths)) {
		for i := range widths {
			widths[i] = lo
		}
		return widths
	}
	// The largest cap that fits: short names keep their natural width.
	low, high := lo, widest
	for low < high {
		mid := (low + high + 1) / 2
		var sum int32
		for _, w := range widths {
			sum += min(w, mid)
		}
		if sum > budget {
			high = mid - 1
		} else {
			low = mid
		}
	}
	for i := range widths {
		widths[i] = min(widths[i], low)
	}
	return widths
}

// Columns of the expanded rows in 1/96 inch from the card edges.
type sceneBodyLayout struct {
	label, field, iconButton [2]int32 // 名称
	wifi, link               [2]int32 // Wi-Fi 自动切换 | 使用当前
	chip, chipRemove         [2]int32
	ssidField, ssidAdd       [2]int32
	handle, rule, picker     [2]int32
	remove, addRule          [2]int32
}

func layoutSceneBody(width int32, u float64) sceneBodyLayout {
	at := func(v float64) int32 { return int32(v*u + .5) }
	left, right := at(20), width-at(20)
	var l sceneBodyLayout
	l.label = [2]int32{left, left + at(60)}
	l.iconButton = [2]int32{right - at(32), right}
	l.field = [2]int32{l.label[1] + at(4), l.iconButton[0] - at(8)}
	mid := left + (right-left)*45/100
	l.wifi = [2]int32{left, mid}
	l.link = [2]int32{mid, right}
	l.chip = [2]int32{left, right}
	l.chipRemove = [2]int32{right - at(28), right - at(4)}
	l.ssidAdd = [2]int32{right - at(28), right}
	l.ssidField = [2]int32{left, l.ssidAdd[0] - at(6)}
	// The Mac rule column is 200 wide including the handle.
	ruleEnd := min(left+at(200), left+(right-left)*42/100)
	l.handle = [2]int32{left, left + at(28)}
	l.rule = [2]int32{l.handle[1] + at(2), ruleEnd}
	l.remove = [2]int32{right - at(28), right}
	l.picker = [2]int32{ruleEnd + at(6), l.remove[0] - at(6)}
	l.addRule = [2]int32{right - at(130), right}
	return l
}

type scenePart uint8

const (
	scenePartNone scenePart = iota
	scenePartToggle
	scenePartCopy
	scenePartTrash
	scenePartIcon
	scenePartLink
	scenePartRemoveSSID
	scenePartAddSSID
	scenePartHandle
	scenePartPicker
	scenePartRemove
	scenePartAddRule
)

func sceneInside(c [2]int32, x int32) bool { return x >= c[0] && x < c[1] }

// sceneHeadPart hit-tests a header. Disabled accessories still take the
// click so that a press next to the copy icon never toggles the card.
func sceneHeadPart(l sceneHeadLayout, x int32, v sceneCardHead) scenePart {
	switch {
	case v.showTrash && sceneInside(l.trash, x):
		return scenePartTrash
	case sceneInside(l.copy, x):
		return scenePartCopy
	case v.expandable:
		return scenePartToggle
	}
	return scenePartNone
}

// sceneBodyPart hit-tests the row of an expanded card.
func sceneBodyPart(kind sceneItemKind, l sceneBodyLayout, x int32) scenePart {
	switch kind {
	case sceneNameItem:
		if sceneInside(l.iconButton, x) {
			return scenePartIcon
		}
	case sceneWifiItem:
		if sceneInside(l.link, x) {
			return scenePartLink
		}
	case sceneSSIDItem:
		if sceneInside(l.chipRemove, x) {
			return scenePartRemoveSSID
		}
	case sceneSSIDAddItem:
		if sceneInside(l.ssidAdd, x) {
			return scenePartAddSSID
		}
	case sceneBindingItem:
		switch {
		case sceneInside(l.handle, x):
			return scenePartHandle
		case sceneInside(l.picker, x):
			return scenePartPicker
		case sceneInside(l.remove, x):
			return scenePartRemove
		}
	case sceneOtherItem:
		if sceneInside(l.picker, x) {
			return scenePartPicker
		}
	case sceneAddRuleItem:
		if sceneInside(l.addRule, x) {
			return scenePartAddRule
		}
	}
	return scenePartNone
}

// sceneLock explains why the open card is read-only, or returns "".
func (c catalog) sceneLock(id string, editable bool) string {
	switch {
	case !editable:
		return "连接期间只读"
	case c.mappings[id].remote:
		return "订阅场景不可修改"
	}
	return ""
}

// sceneNote is the footer of an expanded card: the last error first, then
// a status such as 未读到 Wi-Fi, then why it is read-only, then the Mac note
// on an imported match order. danger selects the error colour.
func (c catalog) sceneNote(id string, editable bool, err, info string) (text string, danger bool) {
	switch {
	case err != "":
		return err, true
	case info != "":
		return info, false
	}
	if lock := c.sceneLock(id, editable); lock != "" {
		return lock, false
	}
	if c.mappings[id].interleaved {
		return "沿用原配置的匹配顺序", false
	}
	return "", false
}

// The saved Wi-Fi names and region codes of every scene, read once per
// library revision with policy. Names are only kept by the open window.
type sceneMatches struct {
	ssids   map[string][]string
	regions map[string][]string
}

func sceneMatchesOf(p autoPolicy) sceneMatches {
	m := sceneMatches{ssids: map[string][]string{}, regions: map[string][]string{}}
	for _, s := range p.scenes {
		for _, name := range s.MatchSSIDs {
			if name = strings.TrimSpace(name); name != "" && !slices.Contains(m.ssids[s.ID], name) {
				m.ssids[s.ID] = append(m.ssids[s.ID], name)
			}
		}
	}
	for code, id := range p.regions {
		m.regions[id] = append(m.regions[id], code)
	}
	for _, codes := range m.regions {
		slices.Sort(codes)
	}
	return m
}

var errEmptySSID = errors.New("SSID 不能为空")

// sceneSSIDEdit adds or removes one Wi-Fi name with the F9 "activation"
// operation, keeping the scene's other names and its regions. ok is false
// when nothing would change.
func (c catalog) sceneSSIDEdit(m sceneMatches, id, ssid string, add bool) (e catalogEdit, ok bool, err error) {
	ssid = strings.TrimSpace(ssid)
	names := slices.Clone(m.ssids[id])
	if add {
		if ssid == "" {
			return catalogEdit{}, false, errEmptySSID
		}
		for _, sc := range c.scenes {
			if sc.id != id && slices.Contains(m.ssids[sc.id], ssid) {
				return catalogEdit{}, false, errors.New(tr("这个 SSID 已用于「"+sc.name+"」", "This SSID is already used by “"+sc.name+"”"))
			}
		}
		if slices.Contains(names, ssid) {
			return catalogEdit{}, false, nil
		}
		names = append(names, ssid)
	} else {
		i := slices.Index(names, ssid)
		if i < 0 {
			return catalogEdit{}, false, nil
		}
		names = slices.Delete(names, i, i+1)
	}
	return catalogEdit{op: "activation", id: id, ssids: strings.Join(names, "\n"), regions: strings.Join(m.regions[id], ",")}, true, nil
}

// sceneWifiLink is the right side of the Wi-Fi row: 使用当前 once a name
// was read, otherwise a request to read it or to open the location settings.
type sceneWifiAction uint8

const (
	sceneWifiRead sceneWifiAction = iota
	sceneWifiUse
	sceneWifiLocation
)

func sceneWifiLink(current string, denied bool) (string, sceneWifiAction) {
	switch {
	case current != "":
		return tr("使用当前："+current, "Use current: "+current), sceneWifiUse
	case denied:
		return "打开位置设置", sceneWifiLocation
	}
	return "读取当前 Wi-Fi", sceneWifiRead
}

// sceneNameEdit renames the scene with the "scene" operation, keeping its
// default line. ok is false when the name is unchanged.
func sceneNameEdit(sc sceneRow, name string) (catalogEdit, bool) {
	if strings.TrimSpace(name) == sc.name {
		return catalogEdit{}, false
	}
	return catalogEdit{op: "scene", id: sc.id, name: name, previousLineID: sc.defaultID, lineID: sc.defaultID}, true
}

// English names of the icon presets, from the Mac ScenarioIconCatalog.
var sceneIconEnglish = map[string]string{
	"home": "Home", "family": "Family", "office": "Office", "work": "Work", "hotel": "Hotel",
	"travel": "Travel", "commute": "Commute", "cafe": "Café", "public_wifi": "Public Wi-Fi",
	"hotspot": "Hotspot", "campus": "Campus", "gaming": "Gaming", "video": "Video", "music": "Music",
	"development": "Development", "server": "Server", "cloud": "Cloud", "privacy": "Privacy",
	"regional": "Local Region", "global": "Global", "direct": "Direct", "secure": "Secure VPN", "general": "General",
}

func sceneIconName(p sceneIcon) string { return tr(p.name, sceneIconEnglish[p.id]) }

// sceneIconMenu lists 自动匹配 and the Mac presets with the saved one
// checked, in the order and with the keys of sceneIconChoices.
func sceneIconMenu(sc sceneRow) ([]menuItem, []string) {
	_, keys, selected := sceneIconChoices(sc)
	auto, ok := sceneIconByID(sc.autoIcon)
	if !ok {
		auto = automaticSceneIcon(sc.name, nil)
	}
	items := make([]menuItem, len(keys))
	items[0].title = auto.emoji + " " + tr("自动匹配 · "+auto.name, "Automatic · "+sceneIconEnglish[auto.id])
	for i, p := range sceneIcons {
		items[i+1].title = p.emoji + " " + sceneIconName(p)
	}
	if len(keys) > len(sceneIcons)+1 {
		items[len(keys)-1].title = fallbackSceneIcon().emoji + " " + tr("保留当前图标（此版本无法显示）", "Keep the current icon (not shown in this version)")
	}
	items[selected].checked = true
	return items, keys
}

func sceneIconPick(sc sceneRow, keys []string, n int) (catalogEdit, bool) {
	icon, set := sceneIconEdit(sc, keys, n)
	if !set {
		return catalogEdit{}, false
	}
	return catalogEdit{op: "scene", id: sc.id, name: sc.name, previousLineID: sc.defaultID, lineID: sc.defaultID, icon: icon, iconSet: true}, true
}

// sceneOutletName is the picker text of a binding or the default line.
func (c catalog) sceneOutletName(id string) string {
	if l := c.line(id); l.id != "" {
		return l.name
	}
	return "选择出口"
}

// sceneOutletMenu lists enabled groups, then lines, like the Mac
// LineTargetPicker, with the latency of each. keep stays listed even when
// it can no longer be chosen. ids holds the line of each item or "".
func (c catalog) sceneOutletMenu(keep string, latency func(string) string) ([]menuItem, []string) {
	var items []menuItem
	var ids []string
	for _, groups := range []bool{true, false} {
		var part []lineRow
		for _, l := range c.lines {
			if (l.id == keep || l.canStartScene()) && isGroupKind(l) == groups {
				part = append(part, l)
			}
		}
		if len(part) == 0 {
			continue
		}
		if len(items) > 0 {
			items, ids = append(items, menuItem{}), append(ids, "")
		}
		title := "线路"
		if groups {
			title = "线路组"
		}
		items, ids = append(items, menuItem{title: title, disabled: true}), append(ids, "")
		for _, l := range part {
			title := l.name
			if t := latency(l.id); t != "" {
				title += " · " + t
			}
			items = append(items, menuItem{title: title, checked: l.id == keep, disabled: !l.canStartScene()})
			ids = append(ids, l.id)
		}
	}
	return items, ids
}

func isGroupKind(l lineRow) bool {
	return l.kind == "group" || l.kind == config.LineTypeSelector || l.kind == config.LineTypeURLTest
}

// sceneDefaultEdit changes 其他流量 with the "defaultOutlet" operation.
func (c catalog) sceneDefaultEdit(id, lineID string) (catalogEdit, bool) {
	sc := c.scene(id)
	if sc.id == "" || sc.subscriptionDefault || c.mappings[id].remote || lineID == sc.defaultID || !c.line(lineID).canStartScene() {
		return catalogEdit{}, false
	}
	return catalogEdit{op: "defaultOutlet", id: id, lineID: lineID, previousLineID: sc.defaultID}, true
}

func (c catalog) sceneBinding(id string, index int) (bindingRow, bool) {
	m := c.mappings[id]
	if index < 0 || index >= len(m.bindings) {
		return bindingRow{}, false
	}
	return m.bindings[index], true
}

// sceneBindingLine changes the line of one binding ("setBinding"), which
// interleaved scenes also allow.
func (c catalog) sceneBindingLine(id string, index int, lineID string) (catalogEdit, bool) {
	b, ok := c.sceneBinding(id, index)
	if !ok || c.mappings[id].remote || b.line == lineID || !c.line(lineID).canStartScene() {
		return catalogEdit{}, false
	}
	return catalogEdit{op: "setBinding", id: id, index: index, ruleID: b.rule, lineID: lineID}, true
}

// sceneOrderFixed reports bindings that cannot be added, removed or moved.
func (c catalog) sceneOrderFixed(id string) bool {
	m := c.mappings[id]
	return m.remote || m.interleaved
}

func (c catalog) sceneBindingRemoval(id string, index int) (catalogEdit, bool) {
	b, ok := c.sceneBinding(id, index)
	if !ok || c.sceneOrderFixed(id) {
		return catalogEdit{}, false
	}
	return catalogEdit{op: "removeBinding", id: id, index: index, ruleID: b.rule}, true
}

// The ≡ handle menu replaces dragging: 上移, 下移, 移到顶部 and 移到底部.
func (c catalog) sceneMoveMenu(id string, index int) []menuItem {
	n := len(c.mappings[id].bindings)
	fixed := c.sceneOrderFixed(id) || n < 2
	return []menuItem{
		{title: "上移", disabled: fixed || index <= 0},
		{title: "下移", disabled: fixed || index >= n-1},
		{},
		{title: "移到顶部", disabled: fixed || index <= 0},
		{title: "移到底部", disabled: fixed || index >= n-1},
	}
}

// sceneBindingMove maps a sceneMoveMenu choice to bindingUp, bindingDown or
// moveBinding, pinned to both rows' rule and line.
func (c catalog) sceneBindingMove(id string, index, choice int) (catalogEdit, bool) {
	m := c.mappings[id]
	items := c.sceneMoveMenu(id, index)
	if index < 0 || index >= len(m.bindings) || choice < 0 || choice >= len(items) || items[choice].disabled || items[choice].title == "" {
		return catalogEdit{}, false
	}
	b := m.bindings[index]
	switch choice {
	case 0:
		return catalogEdit{op: "bindingUp", id: id, index: index, ruleID: b.rule}, true
	case 1:
		return catalogEdit{op: "bindingDown", id: id, index: index, ruleID: b.rule}, true
	}
	to := 0
	if choice == 4 {
		to = len(m.bindings) - 1
	}
	target := func(j int) bindingTarget { return bindingTarget{j, m.bindings[j].rule, m.bindings[j].line} }
	return catalogEdit{op: "moveBinding", id: id, bindingTargets: []bindingTarget{target(index), target(to)}}, true
}

// sceneRuleMenu lists the rules not bound yet, as the Mac 添加规则 menu:
// name · source. Disabled rules cannot be bound on Windows.
func (c catalog) sceneRuleMenu(id string) ([]menuItem, []string) {
	var items []menuItem
	var ids []string
	for _, v := range c.ruleChoices(id) {
		if v.boundAt != 0 {
			continue
		}
		title := v.rule.name
		if src := c.ruleSourceName(v.rule.id); src != "" {
			title += " · " + src
		}
		if !v.rule.enabled {
			title += " · 已停用"
		}
		items = append(items, menuItem{title: title, disabled: !v.available()})
		ids = append(ids, v.rule.id)
	}
	if len(items) == 0 {
		return []menuItem{{title: "（无可用规则）", disabled: true}}, []string{""}
	}
	return items, ids
}

func (c catalog) ruleSourceName(ruleID string) string {
	owner := c.ruleSources[ruleID]
	for _, s := range c.sources {
		if owner != "" && s.ID == owner {
			return s.Name
		}
	}
	return ""
}

// sceneRuleName is the rule column of a binding row.
func (c catalog) sceneRuleName(ruleID string) string {
	for _, r := range c.rules {
		if r.id == ruleID {
			return r.name
		}
	}
	return "（已删除）"
}

// sceneAddBinding appends a rule on the first usable line, as the Mac binds
// a new rule to the first line (Direct).
func (c catalog) sceneAddBinding(id, ruleID string) (catalogEdit, bool) {
	if c.scene(id).id == "" || c.sceneOrderFixed(id) || ruleID == "" {
		return catalogEdit{}, false
	}
	for _, v := range c.ruleChoices(id) {
		if v.rule.id != ruleID {
			continue
		}
		if !v.available() {
			return catalogEdit{}, false
		}
		for _, l := range c.lines {
			if l.canStartScene() {
				return catalogEdit{op: "addBinding", id: id, ruleID: ruleID, lineID: l.id}, true
			}
		}
	}
	return catalogEdit{}, false
}

// sceneCopyName is the Mac copy name, "… 副本", made unique because the
// library rejects a duplicate scene name.
func (c catalog) sceneCopyName(name string) string {
	return c.uniqueSceneName(name + tr(" 副本", " Copy"))
}

func (c catalog) uniqueSceneName(base string) string {
	taken := func(name string) bool {
		return slices.ContainsFunc(c.scenes, func(sc sceneRow) bool { return strings.EqualFold(sc.name, name) })
	}
	name := base
	for n := 2; taken(name); n++ {
		name = fmt.Sprintf("%s %d", base, n)
	}
	return name
}

// sceneBlank is the Mac 添加场景: a new scene named 新场景 on Direct. It
// keeps the current scene and automatic mode when a scene is active.
func (c catalog) sceneBlank() (catalogEdit, bool) {
	line := ""
	for _, l := range c.lines {
		if l.canStartScene() && (l.id == "direct" || l.kind == config.LineTypeDirect) {
			line = l.id
			break
		}
	}
	if line == "" {
		for _, l := range c.lines {
			if l.canStartScene() {
				line = l.id
				break
			}
		}
	}
	if line == "" {
		return catalogEdit{}, false
	}
	return catalogEdit{op: "scene", name: c.uniqueSceneName(tr("新场景", "New Scenario")), lineID: line, keepSelection: c.scene(c.active).id != ""}, true
}

// A new scene or copy is the one ID that was absent before.
func sceneIDs(c catalog) map[string]bool {
	ids := make(map[string]bool, len(c.scenes))
	for _, sc := range c.scenes {
		ids[sc.id] = true
	}
	return ids
}
func newSceneID(before map[string]bool, c catalog) string {
	for _, sc := range c.scenes {
		if !before[sc.id] {
			return sc.id
		}
	}
	return ""
}

// latencyFailed reports a latency label to show in the danger colour.
func latencyFailed(text string) bool { return text == "失败" || text == "超时" }
