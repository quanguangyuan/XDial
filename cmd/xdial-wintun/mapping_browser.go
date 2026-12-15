package main

import "fmt"

// Rule IDs may repeat in separate condition rows. Match the original row,
// rule and previous outlet against the same library revision before writing.
type bindingTarget struct {
	index      int
	rule, line string
}

// Repeated rule IDs can occur in imported conditions. Keep the original
// position on each row, including when only one of those rows is visible.
func (c catalog) mappingChoices(scene string, labels map[string]string) []memberChoice {
	lines := make(map[string]string, len(c.lines))
	for _, l := range c.lines {
		lines[l.id] = l.label()
	}
	bindings := c.mappings[scene].bindings
	rows := make([]memberChoice, 0, len(bindings))
	for i, b := range bindings {
		desc := labels[b.rule]
		if b.conditions > 0 {
			desc += fmt.Sprintf(" · %d 个条件", b.conditions)
		}
		rows = append(rows, memberChoice{b.rule, desc + " → " + lines[b.line], i + 1})
	}
	return rows
}

// References belong to the mapped resource itself, not the final leaf of
// the saved path. In particular an automatic group has no offline winner.
func (c catalog) outletDetails(sc sceneRow, index int) ([]string, []lineUse) {
	bindings := c.mappings[sc.id].bindings
	if index < 0 || index >= len(bindings) {
		return nil, nil
	}
	return c.savedOutletDetails(fmt.Sprintf("%s · 映射 %d", c.sceneLabel(sc), index+1), bindings[index].line)
}

func (c catalog) savedOutletDetails(title, id string) ([]string, []lineUse) {
	uses := c.lineUses[id]
	exit := c.latencyExit(id)
	headers := []string{title + " · 出口 " + c.line(id).label(), "按保存的选择预览 · 未测速，未核实运行中的出口"}
	for _, label := range exit.path {
		headers = append(headers, "线路组 → "+label)
	}
	if exit.reason != "" {
		headers = append(headers, exit.reason)
	} else {
		for _, label := range exit.scope.rows {
			headers = append(headers, "目标 → "+label)
		}
	}
	headers = append(headers, fmt.Sprintf("出口共有 %d 处直接引用", len(uses)))
	return headers, uses
}
