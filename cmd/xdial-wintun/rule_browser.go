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
	words := strings.Fields(strings.ToLower(query))
	var matches []ruleChoice
	for _, v := range rows {
		if limited && ((mapping && !v.available()) || (!mapping && v.rule.refs != 0)) {
			continue
		}
		if matchesMember(v.rule.label, words) {
			matches = append(matches, v)
		}
	}
	return matches
}
