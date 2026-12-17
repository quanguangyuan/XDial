package main

import "fmt"

type settingsPage int

const (
	settingsLines settingsPage = iota
	settingsGroups
	settingsRules
	settingsScenes
)

var settingsPages = [...]struct{ title, add, more string }{
	{"线路", "添加线路 ▾", "线路管理　F3"},
	{"线路组", "添加线路组", "组管理　F5"},
	{"规则", "添加手动规则", "规则管理　F8"},
	{"场景", "添加场景", "场景管理　F2"},
}

// Ordinals always refer to the original catalog. Search results only hold
// display labels, so a list control never receives a server or account field.
func (c catalog) settingsRows(page settingsPage) []memberChoice {
	switch page {
	case settingsLines:
		rows := c.lineChoices()
		for i, l := range c.lines {
			if l.sourceOrdinal != 0 {
				l.source = l.sourceLabel()
			}
			rows[i].label = fmt.Sprintf("%s · %d 处引用", l.label(), l.refs)
			if l.remote {
				rows[i].label += " · 订阅只读"
			}
		}
		return rows
	case settingsGroups:
		return c.groupChoices()
	case settingsRules:
		rows := make([]memberChoice, 0, len(c.rules))
		for i, r := range c.rules {
			label := fmt.Sprintf("%s · %d 处引用", r.label, r.refs)
			if !r.editable {
				label += " · 只读"
			}
			rows = append(rows, memberChoice{r.id, label, i + 1})
		}
		return rows
	case settingsScenes:
		rows := c.sceneChoices()
		for i, r := range rows {
			if r.id == c.active {
				rows[i].label = "当前 · " + r.label
			}
		}
		return rows
	}
	return nil
}

type settingsSelection struct {
	page             settingsPage
	row              memberChoice
	primary, related string
	edit             bool
}

// Check both position and ID before opening an editor, even for identical names.
func (c catalog) settingsSelection(page settingsPage, row memberChoice, editable bool) (settingsSelection, bool) {
	s := settingsSelection{page: page, row: row}
	i := row.ordinal - 1
	if i < 0 || row.id == "" {
		return s, false
	}
	switch page {
	case settingsLines:
		if i >= len(c.lines) || c.lines[i].id != row.id {
			return s, false
		}
		l := c.lines[i]
		s.primary = "查看详情"
		if editable && (l.kind == "vpn" || editableEndpoint(l.kind)) && !l.remote {
			s.edit = true
			s.primary = "编辑线路"
		}
		s.related = "查看引用"
	case settingsGroups:
		if i >= len(c.groups) || c.groups[i].id != row.id {
			return s, false
		}
		s.primary = "查看成员"
		if editable && !c.groups[i].followed {
			s.primary = "管理成员"
		}
		s.related = "关联场景"
	case settingsRules:
		if i >= len(c.rules) || c.rules[i].id != row.id {
			return s, false
		}
		s.primary = "查看详情"
		if editable && c.rules[i].editable {
			s.edit = true
			s.primary = "编辑规则"
		}
		s.related = "引用场景"
	case settingsScenes:
		if i >= len(c.scenes) || c.scenes[i].id != row.id {
			return s, false
		}
		s.primary = "查看详情"
		if editable && !c.mappings[row.id].remote {
			s.edit = true
			s.primary = "编辑场景"
		}
		s.related = "规则映射"
	default:
		return s, false
	}
	return s, true
}

// Settings actions use the same library transaction as the full editors.
// An empty op is a display-only reason, never a request to save.
type settingsQuickAction struct {
	label, op string
	enabled   bool
}

func (c catalog) settingsQuick(page settingsPage, row memberChoice, editable bool) settingsQuickAction {
	sel, ok := c.settingsSelection(page, row, editable)
	if !ok {
		return settingsQuickAction{}
	}
	if !editable {
		return settingsQuickAction{label: "连接期间只读"}
	}
	if page == settingsScenes {
		if row.id == c.active {
			if c.automatic {
				return settingsQuickAction{label: "固定当前场景", op: "select"}
			}
			return settingsQuickAction{label: "当前场景"}
		}
		return settingsQuickAction{label: "选用场景", op: "select"}
	}
	if page != settingsLines {
		return settingsQuickAction{}
	}
	if !sel.edit {
		return settingsQuickAction{label: "仅本地线路"}
	}
	l := c.lines[row.ordinal-1]
	if editableEndpoint(l.kind) {
		if l.enabled && l.refs != 0 {
			return settingsQuickAction{label: "引用中不可停用"}
		}
		if l.enabled {
			return settingsQuickAction{label: "停用线路", op: "endpointState"}
		}
		return settingsQuickAction{label: "启用线路", op: "endpointState", enabled: true}
	}
	if l.enabled {
		if l.refs != 0 {
			return settingsQuickAction{label: "引用中不可停用"}
		}
		return settingsQuickAction{label: "停用线路", op: "vpnState"}
	}
	if l.insecure || !validVPNServer(l.server) {
		return settingsQuickAction{label: "请检查线路"}
	}
	return settingsQuickAction{label: "启用线路", op: "vpnState", enabled: true}
}

func (c catalog) reviewSettingsQuick(page settingsPage, row memberChoice, current func() bool, confirm func(string) bool, save func(catalogEdit)) {
	if !current() {
		return
	}
	a := c.settingsQuick(page, row, true)
	var body string
	switch a.op {
	case "vpnState", "endpointState":
		body = a.label + "？\n\n" + c.lines[row.ordinal-1].actionLabel(row.ordinal) + "\n\n只修改启用状态，不发起连接。"
	case "select":
		body = a.label + "？\n\n" + c.sceneCard(row.id).details()
		if c.automatic {
			body += "\n\n手动选用会关闭自动场景选择。"
		}
		body += "\n只保存场景选择，不发起连接。"
	default:
		return
	}
	if confirm(body) && current() {
		save(catalogEdit{op: a.op, id: row.id, enabled: a.enabled})
	}
}

// Resolve the projected VPN rather than the default outlet. A binding may
// supply the VPN even for a scene with a Direct default. Browsing a disabled
// VPN is useful for repair and must not make it eligible for login.
func (c catalog) settingsSceneVPN(row memberChoice) (memberChoice, bool) {
	if _, ok := c.settingsSelection(settingsScenes, row, false); !ok {
		return memberChoice{}, false
	}
	id := c.scenes[row.ordinal-1].vpnID
	if id != "" {
		for i, line := range c.lines {
			if line.id == id && line.kind == "vpn" {
				return memberChoice{id: id, ordinal: i + 1, label: line.label()}, true
			}
		}
	}
	return memberChoice{}, false
}

// The settings row is an identity check, never a request to activate a scene.
func (c catalog) sceneLoginSelection(row memberChoice, sample bool) systemSelection {
	if _, ok := c.settingsSelection(settingsScenes, row, false); !ok {
		return systemSelection{}
	}
	// Work on the value receiver only. The tray keeps its original active ID.
	c.active = row.id
	return c.systemSelection(sample)
}

type settingsLoginReview struct {
	page        settingsPage
	selection   systemSelection
	scene, line string
	count       int
	ordinal     int
	once        bool
	payload     string // canonical scoped gateway reviewed by the user
}

func (c catalog) reviewSceneLogin(row memberChoice, lib string) (settingsLoginReview, error) {
	r, _, err := c.sceneLoginPlan(row, lib)
	return r, err
}

// Only an explicit F10 scene action can use an inactive scene. Pin both the
// original row and the exact gateway/prefix payload, never just the count.
func (c catalog) sceneLoginPlan(row memberChoice, lib string) (settingsLoginReview, sceneComparison, error) {
	sel := c.sceneLoginSelection(row, false)
	if sel.server == "" {
		return settingsLoginReview{}, sceneComparison{}, errChanged
	}
	pair, err := c.settingsSceneCheck(lib, row)
	if err != nil {
		return settingsLoginReview{}, sceneComparison{}, err
	}
	scope, err := pair.selected.program.connectable()
	if err != nil {
		return settingsLoginReview{}, sceneComparison{}, err
	}
	return settingsLoginReview{page: settingsScenes, selection: sel, scene: pair.selected.scene, line: pair.selected.line, count: len(scope), ordinal: row.ordinal, once: row.id != c.active, payload: scopedGateway(sel.server, scope)}, pair, nil
}

func (r settingsLoginReview) checkedScene(c catalog, row memberChoice, lib string) (sceneComparison, error) {
	if !r.permits(r.selection, true) || row.id != r.selection.scene || row.ordinal != r.ordinal {
		return sceneComparison{}, errChanged
	}
	fresh, pair, err := c.sceneLoginPlan(row, lib)
	if err != nil || fresh != r {
		return sceneComparison{}, errChanged
	}
	return pair, nil
}

// An explicit line action uses the gateway policy even if the chosen line
// is also the saved scene VPN. Never infer scope from the temporary flag.
func (c catalog) reviewLineLogin(row memberChoice, lib string) (settingsLoginReview, error) {
	sel := c.accountSelection(row, false)
	if sel.server == "" || c.checkSnapshot(lib) != nil {
		return settingsLoginReview{}, errChanged
	}
	if _, err := sel.review(c, false); err != nil {
		return settingsLoginReview{}, err
	}
	line, _ := c.cardLine(sel.line)
	return settingsLoginReview{page: settingsLines, selection: sel, line: line}, nil
}

func (r settingsLoginReview) permits(sel systemSelection, scoped bool) bool {
	if sel.server == "" || sel != r.selection {
		return false
	}
	switch r.page {
	case settingsLines:
		return !scoped && r.count == 0 && r.payload == "" && !r.once
	case settingsScenes:
		return scoped && !sel.temporary && r.count > 0 && r.ordinal > 0 && r.payload != ""
	}
	return false
}
