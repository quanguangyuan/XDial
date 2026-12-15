package main

import (
	"fmt"
	"strings"
)

// Walk backwards through the saved graph. A scene may use several routes to
// the same group. Report the strongest relationship once, never a runtime hit.
func (c catalog) groupSceneImpact(id string) string {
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
	rank := func(outlet string) int {
		switch {
		case !referenced[outlet]:
			return 0
		case !enabled[id]:
			return 1
		case outlet == id:
			return 4
		case selected[outlet]:
			return 3
		case candidate[outlet]:
			return 2
		default:
			return 1
		}
	}
	labels := []string{"", "未选或停用分支", "自动组候选", "父组已选", "直接引用"}
	var rows []string
	total := 0
	for i, sc := range c.scenes {
		level := rank(sc.defaultID)
		for _, b := range c.mappings[sc.id].bindings {
			level = max(level, rank(b.line))
		}
		if level == 0 {
			continue
		}
		total++
		if len(rows) >= 5 && sc.id != c.active {
			continue
		}
		row := fmt.Sprintf("F2 第 %d 项 · %s · %s", i+1, c.sceneLabel(sc), labels[level])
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
