package main

import (
	"fmt"
	"slices"

	"github.com/kafeifei/xdial/core/config"
)

type vpnChoice struct {
	lineID, ruleID string
	mapping        int // original F6 number in this snapshot, zero for the default
}

type vpnChange struct{ before, after vpnChoice }

// ActiveVPNLine chooses the first enabled VPN binding, then the default.
// Locate its first occurrence even if the same line is also the default.
func locateVPN(id string, bindings []config.RuleBinding) vpnChoice {
	if id != "" {
		for i, b := range bindings {
			if b.LineID == id {
				return vpnChoice{lineID: id, ruleID: b.RuleSetID, mapping: i + 1}
			}
		}
	}
	return vpnChoice{lineID: id}
}

// Use the worker's projected choice and the full scene order, never the
// filtered list. A later reference to the same line does not take over.
func (c catalog) savedVPN(sc sceneRow) vpnChoice {
	if sc.vpnID != "" {
		for i, b := range c.mappings[sc.id].bindings {
			if b.line == sc.vpnID {
				return vpnChoice{lineID: sc.vpnID, ruleID: b.rule, mapping: i + 1}
			}
		}
	}
	return vpnChoice{lineID: sc.vpnID}
}

func (c catalog) vpnOrigin(v vpnChoice) string {
	if v.lineID == "" {
		return "无"
	}
	if v.mapping == 0 {
		return "默认出口"
	}
	for i, r := range c.rules {
		if r.id == v.ruleID {
			return fmt.Sprintf("F6 第 %d 条映射 · F8 #%d", v.mapping, i+1)
		}
	}
	return fmt.Sprintf("F6 第 %d 条映射", v.mapping)
}

func (c catalog) proposedVPN(e catalogEdit) (string, bool) {
	change, ok := c.projectVPNChange(e)
	return change.after.lineID, ok
}

// The core only needs IDs, line types and enabled flags to resolve this
// selection. Do not reopen a library or include server fields in the preview.
func (c catalog) projectVPNChange(e catalogEdit) (vpnChange, bool) {
	sc := c.scene(e.id)
	m := c.mappings[e.id]
	if e.op == "scene" && e.id == "" {
		// A new scene starts with no bindings. Its durable ID is allocated only on save.
		if e.keepSelection && c.scene(c.active).id == "" {
			return vpnChange{}, false
		}
		sc = sceneRow{id: "preview"}
		m = mappingRow{}
	}
	if sc.id == "" || m.remote {
		return vpnChange{}, false
	}
	switch e.op {
	case "newGroupOutlet":
		// A newly created group cannot itself be a single-target VPN.
		if sc.subscriptionDefault || sc.defaultID != e.previousLineID {
			return vpnChange{}, false
		}
	case "scene", "defaultOutlet", "setBinding", "setBindings", "addBinding", "addBindings":
		target := c.line(e.lineID)
		if !target.enabled || target.emptyGroup {
			return vpnChange{}, false
		}
	default:
		if m.interleaved {
			return vpnChange{}, false
		}
	}
	s := config.Scenario{ID: sc.id, DefaultLineID: sc.defaultID}
	for _, b := range m.bindings {
		s.Bindings = append(s.Bindings, config.RuleBinding{RuleSetID: b.rule, LineID: b.line})
	}
	// Capture before applying moves or deletions, which reuse the backing slice.
	change := vpnChange{before: c.savedVPN(sc)}
	switch e.op {
	case "newGroupOutlet":
		s.DefaultLineID = ""
	case "scene", "defaultOutlet":
		if sc.subscriptionDefault || sc.defaultID != e.previousLineID {
			return vpnChange{}, false
		}
		s.DefaultLineID = e.lineID
	case "setBinding":
		if e.index < 0 || e.index >= len(s.Bindings) || s.Bindings[e.index].RuleSetID != e.ruleID {
			return vpnChange{}, false
		}
		s.Bindings[e.index].LineID = e.lineID
	case "bindingUp", "bindingDown", "removeBinding":
		if e.index < 0 || e.index >= len(s.Bindings) || s.Bindings[e.index].RuleSetID != e.ruleID || s.Bindings[e.index].LineID != e.lineID {
			return vpnChange{}, false
		}
		if e.op == "removeBinding" {
			s.Bindings = slices.Delete(s.Bindings, e.index, e.index+1)
		} else if !moveOne(s.Bindings, e.index, e.op == "bindingUp") {
			return vpnChange{}, false
		}
	case "reorderBindings":
		next, ok := reorderedBindings(s.Bindings, s.Bindings, e.bindingTargets)
		if !ok {
			return vpnChange{}, false
		}
		s.Bindings = next
	case "setBindings", "removeBindings", "moveBinding":
		seen, err := checkedBindingTargets(s.Bindings, e.bindingTargets)
		if err != nil {
			return vpnChange{}, false
		}
		switch e.op {
		case "removeBindings":
			s.Bindings = withoutBindings(s.Bindings, seen)
		case "moveBinding":
			if len(e.bindingTargets) != 2 || !moveTo(s.Bindings, e.bindingTargets[0].index, e.bindingTargets[1].index) {
				return vpnChange{}, false
			}
		default:
			for j := range seen {
				s.Bindings[j].LineID = e.lineID
			}
		}
	case "addBinding", "addBindings":
		if m.interleaved {
			return vpnChange{}, false
		}
		ids := e.ruleIDs
		if e.op == "addBinding" {
			ids = []string{e.ruleID}
		}
		if len(ids) == 0 {
			return vpnChange{}, false
		}
		for _, id := range ids {
			s.Bindings = append(s.Bindings, config.RuleBinding{RuleSetID: id, LineID: e.lineID})
		}
	default:
		return vpnChange{}, false
	}
	p := config.Profile{ActiveScenarioID: s.ID, Scenarios: []config.Scenario{s}, Lines: make([]config.Line, len(c.lines))}
	for i, l := range c.lines {
		p.Lines[i] = config.Line{ID: l.id, Type: l.kind, Enabled: l.enabled}
	}
	if v := p.ActiveVPNLine(); v != nil {
		change.after = locateVPN(v.ID, s.Bindings)
	}
	return change, true
}

// Existing scenes share the F3 default-outlet review, including the old
// outlet and any group details. A new scene has no prior default.
func (c catalog) sceneEditPreview(e catalogEdit) (string, bool) {
	if e.op != "scene" {
		return "", false
	}
	preview, ok := c.vpnPreview(e)
	if !ok {
		return "", false
	}
	var details string
	if e.id == "" {
		for i, l := range c.lines {
			if l.id == e.lineID {
				details = fmt.Sprintf("新默认线路　F3 第 %d 条 · %s", i+1, l.label())
				break
			}
		}
	} else {
		_, details, ok = c.sceneOutletChange(e.id, e.lineID)
	}
	if !ok || details == "" {
		return "", false
	}
	return fmt.Sprintf("场景名称　%s\n%s\n\n%s", safeLabel(e.name), details, preview), true
}

func (c catalog) vpnPreview(e catalogEdit) (string, bool) {
	change, ok := c.projectVPNChange(e)
	if !ok {
		return "", false
	}
	return c.formatVPNPreview(e, change), true
}

func (c catalog) formatVPNPreview(e catalogEdit, change vpnChange) string {
	before, next := change.before.lineID, change.after.lineID
	label := func(id string) string {
		for i, l := range c.lines {
			if id != "" && l.id == id {
				return fmt.Sprintf("F3 第 %d 条 · %s", i+1, l.label())
			}
		}
		return "无可拨 VPN"
	}
	if e.op == "scene" && e.id == "" {
		current := c.scene(c.active)
		active := "暂无场景"
		if current.id != "" {
			active = c.sceneLabel(current)
		}
		automatic := "自动选择保持关闭"
		if c.automatic {
			automatic = "自动选择将关闭"
		}
		action := "选中新场景"
		if e.keepSelection {
			action = "保留当前场景"
			if c.automatic {
				automatic = "自动选择保持开启"
			}
		}
		candidate := label(next)
		if next != "" && !c.line(next).usable() {
			candidate += "（当前无法拨号）"
		}
		return fmt.Sprintf("当前场景　%s\n当前单目标 VPN　%s\n新场景单目标 VPN　%s\n\n保存后%s，%s。不会发起连接。确认新建？", active, label(current.vpnID), candidate, action, automatic)
	}
	status := "单目标 VPN 将改变"
	if next == "" {
		status = "保存后无可拨 VPN"
	} else if next == before {
		status = "单目标 VPN 保持不变"
	}
	switch e.op {
	case "scene", "defaultOutlet":
		if next != "" {
			if change.after.mapping > 0 {
				status += fmt.Sprintf("\nF6 第 %d 条映射优先于默认出口", change.after.mapping)
			} else {
				status += "\n保存后采用新默认出口"
			}
		}
	case "setBinding", "setBindings", "bindingUp", "bindingDown", "moveBinding", "reorderBindings", "removeBinding", "removeBindings", "addBinding", "addBindings":
		if before != "" || next != "" {
			status += fmt.Sprintf("\n当前来源　%s\n保存后来源　%s", c.vpnOrigin(change.before), c.vpnOrigin(change.after))
		}
	}
	if next != "" && !c.line(next).usable() {
		status += "\n保存后的单目标 VPN 当前无法拨号"
	}
	return fmt.Sprintf("%s\n当前配置　%s\n保存后　　%s\n\n仅保存配置，不切换场景或发起连接。确认保存？", status, label(before), label(next))
}
