package main

import (
	"fmt"
	"slices"

	"github.com/kafeifei/xdial/core/config"
)

// The label is presentation only. The saved owner ID and exact row identify
// the destination even when several scenes or rules share a display name.
type lineUse struct {
	label, kind, owner string
	index              int
}

// Index direct references in the saved graph, not runtime traffic. Keep only
// display labels and ordinals. Fetch URLs and private condition values stay out.
func lineReferences(p *config.Profile, sources []editRecord) map[string][]lineUse {
	return lineReferencesExcept(p, sources, nil)
}

// Skip downloads removed with a source without renumbering surviving rules.
func lineReferencesExcept(p *config.Profile, sources []editRecord, removed map[string]bool) map[string][]lineUse {
	uses := map[string][]lineUse{}
	add := func(id string, use lineUse) {
		if id != "" {
			uses[id] = append(uses[id], use)
		}
	}
	rules := map[string]string{}
	for i, r := range p.RuleSets {
		rules[r.ID] = fmt.Sprintf("规则 %d · %s", i+1, safeLabel(r.Name))
	}
	for i, sc := range p.Scenarios {
		title := fmt.Sprintf("场景 %d · %s", i+1, safeLabel(sc.Name))
		add(sc.DefaultLineID, lineUse{title + " · 默认线路", "default", sc.ID, -1})
		for j, b := range sc.Bindings {
			add(b.LineID, lineUse{fmt.Sprintf("%s · 映射 %d · %s", title, j+1, rules[b.RuleSetID]), "mapping", sc.ID, j})
		}
	}
	groupNumber := 0
	for _, g := range p.Lines {
		if !g.IsGroup() {
			continue
		}
		groupNumber++
		for j, id := range g.GroupMembers {
			label := fmt.Sprintf("线路组 %d · %s · 成员 %d", groupNumber, safeLabel(g.Name), j+1)
			if g.Type == config.LineTypeSelector && (id == g.GroupDefault || g.GroupDefault == "" && j == 0) {
				label += " · 固定出口"
			}
			add(id, lineUse{label, "group", g.ID, j})
		}
	}
	var visit func(config.RuleSet, string)
	visit = func(r config.RuleSet, label string) {
		if r.Type == config.RuleSetTypeURL || r.FetchLineID != "" {
			add(r.EffectiveFetchLineID(), lineUse{label: label + " · 下载线路"})
		}
		for j, child := range r.Conditions {
			visit(child, fmt.Sprintf("%s · 条件 %d", label, j+1))
		}
	}
	for _, r := range p.RuleSets {
		if !removed[r.ID] {
			visit(r, rules[r.ID])
		}
	}
	for i, src := range sources {
		if src.Source != nil {
			id := src.Source.FetchLineID
			if id == "" {
				id = "direct"
			}
			add(id, lineUse{label: fmt.Sprintf("订阅 %d · %s · 下载线路", i+1, safeLabel(src.Name))})
		}
	}
	return uses
}

// Resolve once per scene, before filtering or expanding indirect group paths.
func (c catalog) sceneVPNOrigins() map[string]vpnChoice {
	origins := make(map[string]vpnChoice)
	for _, sc := range c.scenes {
		if sc.vpnID != "" {
			origins[sc.id] = c.savedVPN(sc)
		}
	}
	return origins
}

func (v vpnChoice) matchesUse(id string, u lineUse) bool {
	if v.lineID == "" || v.lineID != id {
		return false
	}
	if v.mapping == 0 {
		return u.kind == "default"
	}
	return u.kind == "mapping" && u.index+1 == v.mapping
}

func (v vpnChoice) mappingRole(id string, u lineUse) string {
	if v.matchesUse(id, u) {
		return "来源"
	}
	if v.mapping > 0 && v.lineID == id && u.index+1 > v.mapping {
		return "重复"
	}
	return "普通"
}

func (v vpnChoice) referenceLabel(id string, u lineUse) string {
	if v.matchesUse(id, u) {
		return "【单目标来源】" + u.label
	}
	if u.kind == "mapping" && v.mappingRole(id, u) == "重复" {
		return u.label + fmt.Sprintf(" · 重复引用（F6 第 %d 条优先）", v.mapping)
	}
	if u.kind == "default" && v.mapping > 0 {
		return u.label + fmt.Sprintf(" · 单目标由 F6 第 %d 条决定", v.mapping)
	}
	return u.label
}

// The direct index also drives deletion protection. Keep it intact and only
// expand parent-group paths for the line the user actually inspects.
func (c catalog) lineBrowserUses(id string) []lineUse {
	direct := slices.Clone(c.lineUses[id])
	origins := c.sceneVPNOrigins()
	for i, ref := range direct {
		direct[i].label = origins[ref.owner].referenceLabel(id, ref)
	}
	for _, ref := range direct {
		if ref.kind != "group" {
			continue
		}
		ranks := c.groupOutletRanks(id)
		delete(ranks, id) // Direct scene rows already have their own saved positions.
		indirect := c.sceneUsesByOutlet(ranks)
		for i := range indirect {
			indirect[i].label = "经线路组 · " + indirect[i].label
		}
		return append(direct, indirect...)
	}
	return direct
}

func (c catalog) lineChoices() []memberChoice {
	rows := make([]memberChoice, 0, len(c.lines))
	for i, l := range c.lines {
		rows = append(rows, memberChoice{l.id, l.label(), i + 1})
	}
	return rows
}

// Preserve the full catalog numbering across both dialogs and F3. The
// editable default may still refer to an unavailable line. It stays visible
// for diagnosis but is never offered as a new binding.
func (c catalog) outletChoices(keep string) []memberChoice {
	var rows []memberChoice
	for i, l := range c.lines {
		if l.id != "" && (l.id == keep || l.canStartScene()) {
			rows = append(rows, memberChoice{l.id, l.label(), i + 1})
		}
	}
	return rows
}

func (l lineRow) canStartScene() bool { return l.id != "" && l.enabled && !l.emptyGroup }

// Identify both resources by their original positions, never by display name.
func (c catalog) sceneOutletChange(sceneID, lineID string) (catalogEdit, string, bool) {
	sc := c.scene(sceneID)
	if sc.id == "" || c.mappings[sceneID].remote || sc.subscriptionDefault || sc.defaultID == lineID || !c.line(lineID).canStartScene() {
		return catalogEdit{}, "", false
	}
	sceneNumber := 0
	for i, s := range c.scenes {
		if s.id == sceneID {
			sceneNumber = i + 1
			break
		}
	}
	label := func(id string) string {
		for i, l := range c.lines {
			if l.id == id {
				return fmt.Sprintf("F3 第 %d 条 · %s", i+1, l.label())
			}
		}
		return "未指定"
	}
	e := catalogEdit{op: "defaultOutlet", id: sc.id, previousLineID: sc.defaultID, lineID: lineID}
	body := fmt.Sprintf("F2 第 %d 项 · %s\n原默认出口　%s\n新默认出口　%s\n保留 %d 条规则映射和自动选择设置。", sceneNumber, c.sceneLabel(sc), label(sc.defaultID), label(lineID), sc.bindings)
	for i, g := range c.groups {
		if g.id != lineID {
			continue
		}
		mode := "自动选择 · 未测速"
		if !g.automatic {
			mode = "固定出口 · " + label(g.selected)
		}
		body += fmt.Sprintf("\nF5 第 %d 组 · %d 个成员 · %s\n场景引用整个组，后续组内选线会影响该场景。", i+1, len(g.members), mode)
		break
	}
	return e, body, true
}

func (c catalog) localGroupTargets() []memberChoice {
	rows := c.sceneChoices()
	targets := rows[:0]
	for i, r := range rows {
		if !c.mappings[r.id].remote && !c.scenes[i].subscriptionDefault {
			if r.id == c.active {
				r.label = "当前场景 · " + r.label
			}
			targets = append(targets, r)
		}
	}
	return targets
}
