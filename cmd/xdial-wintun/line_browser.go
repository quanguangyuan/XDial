package main

import (
	"fmt"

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
		visit(r, rules[r.ID])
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
