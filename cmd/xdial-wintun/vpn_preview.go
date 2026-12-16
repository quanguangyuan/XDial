package main

import (
	"fmt"
	"slices"

	"github.com/kafeifei/xdial/core/config"
)

// The core only needs IDs, line types and enabled flags to resolve this
// selection. Do not reopen a library or include server fields in the preview.
func (c catalog) proposedVPN(e catalogEdit) (string, bool) {
	sc := c.scene(e.id)
	m := c.mappings[e.id]
	if e.op == "scene" && e.id == "" {
		// A new scene starts with no bindings. Its durable ID is allocated only on save.
		if e.keepSelection && c.scene(c.active).id == "" {
			return "", false
		}
		sc = sceneRow{id: "preview"}
		m = mappingRow{}
	}
	if sc.id == "" || m.remote {
		return "", false
	}
	switch e.op {
	case "newGroupOutlet":
		// A newly created group cannot itself be a single-target VPN.
		if sc.subscriptionDefault || sc.defaultID != e.previousLineID {
			return "", false
		}
	case "scene", "defaultOutlet", "setBinding", "setBindings", "addBinding", "addBindings":
		target := c.line(e.lineID)
		if !target.enabled || target.emptyGroup {
			return "", false
		}
	default:
		if m.interleaved {
			return "", false
		}
	}
	s := config.Scenario{ID: sc.id, DefaultLineID: sc.defaultID}
	for _, b := range m.bindings {
		s.Bindings = append(s.Bindings, config.RuleBinding{RuleSetID: b.rule, LineID: b.line})
	}
	switch e.op {
	case "newGroupOutlet":
		s.DefaultLineID = ""
	case "scene", "defaultOutlet":
		if sc.subscriptionDefault || sc.defaultID != e.previousLineID {
			return "", false
		}
		s.DefaultLineID = e.lineID
	case "setBinding":
		if e.index < 0 || e.index >= len(s.Bindings) || s.Bindings[e.index].RuleSetID != e.ruleID {
			return "", false
		}
		s.Bindings[e.index].LineID = e.lineID
	case "bindingUp", "bindingDown", "removeBinding":
		if e.index < 0 || e.index >= len(s.Bindings) || s.Bindings[e.index].RuleSetID != e.ruleID || s.Bindings[e.index].LineID != e.lineID {
			return "", false
		}
		if e.op == "removeBinding" {
			s.Bindings = slices.Delete(s.Bindings, e.index, e.index+1)
		} else if !moveOne(s.Bindings, e.index, e.op == "bindingUp") {
			return "", false
		}
	case "reorderBindings":
		next, ok := reorderedBindings(s.Bindings, s.Bindings, e.bindingTargets)
		if !ok {
			return "", false
		}
		s.Bindings = next
	case "setBindings", "removeBindings", "moveBinding":
		seen, err := checkedBindingTargets(s.Bindings, e.bindingTargets)
		if err != nil {
			return "", false
		}
		switch e.op {
		case "removeBindings":
			s.Bindings = withoutBindings(s.Bindings, seen)
		case "moveBinding":
			if len(e.bindingTargets) != 2 || !moveTo(s.Bindings, e.bindingTargets[0].index, e.bindingTargets[1].index) {
				return "", false
			}
		default:
			for j := range seen {
				s.Bindings[j].LineID = e.lineID
			}
		}
	case "addBinding", "addBindings":
		if m.interleaved {
			return "", false
		}
		ids := e.ruleIDs
		if e.op == "addBinding" {
			ids = []string{e.ruleID}
		}
		if len(ids) == 0 {
			return "", false
		}
		for _, id := range ids {
			s.Bindings = append(s.Bindings, config.RuleBinding{RuleSetID: id, LineID: e.lineID})
		}
	default:
		return "", false
	}
	p := config.Profile{ActiveScenarioID: s.ID, Scenarios: []config.Scenario{s}, Lines: make([]config.Line, len(c.lines))}
	for i, l := range c.lines {
		p.Lines[i] = config.Line{ID: l.id, Type: l.kind, Enabled: l.enabled}
	}
	if v := p.ActiveVPNLine(); v != nil {
		return v.ID, true
	}
	return "", true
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
	next, ok := c.proposedVPN(e)
	if !ok {
		return "", false
	}
	before := c.scene(e.id).vpnID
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
		return fmt.Sprintf("当前场景　%s\n当前单目标 VPN　%s\n新场景单目标 VPN　%s\n\n保存后%s，%s。不会发起连接。确认新建？", active, label(current.vpnID), candidate, action, automatic), true
	}
	status := "单目标 VPN 将改变"
	if next == "" {
		status = "保存后无可拨 VPN"
	} else if next == before {
		status = "单目标 VPN 保持不变"
	}
	// Default-only edits preserve the binding order. Explain which saved
	// binding won without running a second selection algorithm.
	if next != "" && (e.op == "scene" || e.op == "defaultOutlet") {
		source := "保存后采用新默认出口"
		for i, b := range c.mappings[e.id].bindings {
			if b.line == next {
				source = fmt.Sprintf("F6 第 %d 条映射优先于默认出口", i+1)
				break
			}
		}
		status += "\n" + source
		if !c.line(next).usable() {
			status += "\n保存后的单目标 VPN 当前无法拨号"
		}
	}
	return fmt.Sprintf("%s\n当前配置　%s\n保存后　　%s\n\n仅保存配置，不切换场景或发起连接。确认保存？", status, label(before), label(next)), true
}
