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
