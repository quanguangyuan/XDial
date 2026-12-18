package main

import (
	"fmt"
	"strings"
)

// Use only projected labels, never rule contents, URLs or subscription IDs.
// An F6 binding belongs to one scene. References in other scenes do not
// prevent adding this rule to the selected scene.
type ruleChoice struct {
	rule    ruleRow
	ordinal int
	boundAt int
}

func (c catalog) ruleChoices(sceneID string) []ruleChoice {
	bound := make(map[string]int)
	for i, b := range c.mappings[sceneID].bindings {
		if bound[b.rule] == 0 {
			bound[b.rule] = i + 1
		}
	}
	rows := make([]ruleChoice, 0, len(c.rules))
	for i, r := range c.rules {
		rows = append(rows, ruleChoice{r, i + 1, bound[r.id]})
	}
	return rows
}

func (v ruleChoice) available() bool { return v.rule.enabled && v.boundAt == 0 }

func (v ruleChoice) title(mapping bool) string {
	label := fmt.Sprintf("%d. %s", v.ordinal, v.rule.label)
	if mapping {
		if v.boundAt > 0 {
			label += fmt.Sprintf(" · 已绑定到第 %d 条映射", v.boundAt)
		}
		if v.available() {
			label += " · 可添加"
		}
	} else if !v.rule.editable {
		label += " · 只读"
	}
	return label + fmt.Sprintf(" · %d 处引用", v.rule.refs)
}

func filterRules(rows []ruleChoice, query string, mapping, limited bool) []ruleChoice {
	wanted, words := numberedQuery(strings.Fields(strings.ToLower(query)))
	var matches []ruleChoice
	for _, v := range rows {
		if wanted != nil && !wanted[v.ordinal] {
			continue
		}
		if limited && ((mapping && !v.available()) || (!mapping && v.rule.refs != 0)) {
			continue
		}
		if matchesMember(v.rule.label, words) {
			matches = append(matches, v)
		}
	}
	return matches
}

// A repeated rule can have several condition subsets in the same scene.
// Keep the scene ID and binding index together throughout navigation.
func (c catalog) ruleUses(ruleID string) []lineUse {
	lines := make(map[string]string, len(c.lines))
	for _, l := range c.lines {
		lines[l.id] = l.label()
	}
	var uses []lineUse
	for n, sc := range c.scenes {
		for j, b := range c.mappings[sc.id].bindings {
			if b.rule != ruleID {
				continue
			}
			label := fmt.Sprintf("场景 %d · %s · 映射 %d → %s", n+1, sc.name, j+1, lines[b.line])
			if b.conditions > 0 {
				label += fmt.Sprintf(" · %d 个条件", b.conditions)
			}
			uses = append(uses, lineUse{label, "mapping", sc.id, j})
		}
	}
	return uses
}

func (c catalog) referenceChoices(uses []lineUse) []memberChoice {
	rows := make([]memberChoice, 0, len(uses))
	for i, use := range uses {
		label := use.label
		var source string
		switch use.kind {
		case "default", "mapping":
			m := c.mappings[use.owner]
			source = m.source
			if m.remote {
				label += " · 订阅只读"
			}
		case "group":
			source = c.line(use.owner).source
		}
		if source != "" {
			label += " · 来源 " + source
		}
		rows = append(rows, memberChoice{use.owner, label, i + 1})
	}
	return rows
}

func (c catalog) ruleBindingBlock(sceneID, ruleID string) string {
	m, ok := c.mappings[sceneID]
	if !ok || m.remote {
		return "场景只读"
	}
	for i, b := range m.bindings {
		if b.rule == ruleID {
			return fmt.Sprintf("已绑定到第 %d 条映射", i+1)
		}
	}
	if m.interleaved {
		return "交错顺序不可追加"
	}
	return ""
}
