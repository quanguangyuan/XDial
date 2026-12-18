package main

import (
	"fmt"
	"strings"
)

var groupRelationLabels = [...]string{"", "未选或停用分支", "自动组候选", "父组已选", "直接引用"}

// Walk backwards through the saved graph. Both the summary and the full
// reference list use the same relationship for each saved outlet.
func (c catalog) groupOutletRanks(id string) map[string]int {
	all, possible, fixed := map[string][]string{}, map[string][]string{}, map[string][]string{}
	enabled := map[string]bool{}
	for _, l := range c.lines {
		enabled[l.id] = l.enabled
	}
	for _, g := range c.groups {
		for _, child := range g.members {
			all[child] = append(all[child], g.id)
			if !enabled[g.id] || !enabled[child] {
				continue
			}
			if g.automatic || g.selected == child {
				possible[child] = append(possible[child], g.id)
			}
			if !g.automatic && g.selected == child {
				fixed[child] = append(fixed[child], g.id)
			}
		}
	}
	referenced := membershipClosure(all, id)
	candidate := membershipClosure(possible, id)
	selected := membershipClosure(fixed, id)
	ranks := make(map[string]int, len(referenced))
	for outlet := range referenced {
		switch {
		case !enabled[id]:
			ranks[outlet] = 1
		case outlet == id:
			ranks[outlet] = 4
		case selected[outlet]:
			ranks[outlet] = 3
		case candidate[outlet]:
			ranks[outlet] = 2
		default:
			ranks[outlet] = 1
		}
	}
	return ranks
}

// A scene may use several routes to the same group. Report the strongest
// relationship once in the short confirmation, never a runtime hit.
func (c catalog) groupSceneImpact(id string) string {
	rank := c.groupOutletRanks(id)
	var rows []string
	total := 0
	for i, sc := range c.scenes {
		level := rank[sc.defaultID]
		for _, b := range c.mappings[sc.id].bindings {
			level = max(level, rank[b.line])
		}
		if level == 0 {
			continue
		}
		total++
		if len(rows) >= 5 && sc.id != c.active {
			continue
		}
		row := fmt.Sprintf("F2 第 %d 项 · %s · %s", i+1, c.sceneLabel(sc), groupRelationLabels[level])
		if sc.id == c.active {
			rows = append([]string{"当前 · " + row}, rows...)
		} else {
			rows = append(rows, row)
		}
	}
	if total == 0 {
		return "没有场景通过默认出口或规则映射引用此组。"
	}
	rows = rows[:min(5, len(rows))]
	if total > len(rows) {
		rows = append(rows, fmt.Sprintf("另有 %d 个场景", total-len(rows)))
	}
	return fmt.Sprintf("关联 %d 个场景（按已保存配置）\n%s", total, strings.Join(rows, "\n"))
}

// Keep every matching binding, including repeated rules and inactive paths.
// Navigation uses saved IDs and original positions even after a search.
func (c catalog) groupSceneUses(id string) []lineUse {
	return c.sceneUsesByOutlet(c.groupOutletRanks(id))
}

func (c catalog) sceneUsesByOutlet(rank map[string]int) []lineUse {
	lines, rules := map[string]string{}, map[string]string{}
	for i, l := range c.lines {
		if rank[l.id] != 0 {
			lines[l.id] = fmt.Sprintf("F3 第 %d 条 · %s", i+1, l.label())
		}
	}
	for _, r := range c.rules {
		rules[r.id] = r.label
	}
	var active, others []lineUse
	for n, sc := range c.scenes {
		add := func(outlet, kind string, index int, description string) {
			level := rank[outlet]
			if level == 0 {
				return
			}
			label := fmt.Sprintf("F2 第 %d 项 · %s · %s · %s → %s", n+1, sc.name, groupRelationLabels[level], description, lines[outlet])
			use := lineUse{label, kind, sc.id, index}
			if sc.id == c.active {
				active = append(active, use)
			} else {
				others = append(others, use)
			}
		}
		add(sc.defaultID, "default", -1, "默认出口")
		for j, b := range c.mappings[sc.id].bindings {
			if rank[b.line] != 0 {
				add(b.line, "mapping", j, fmt.Sprintf("映射 %d · %s", j+1, rules[b.rule]))
			}
		}
	}
	return append(active, others...)
}
