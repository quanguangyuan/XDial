package main

import "fmt"

func (c catalog) sceneLabel(sc sceneRow) string {
	label := sc.name
	m := c.mappings[sc.id]
	if m.source != "" {
		label += " · " + m.source
	}
	if m.remote {
		label += " · 订阅只读"
	}
	return label
}

func (c catalog) sceneChoices() []memberChoice {
	lines := make(map[string]string, len(c.lines))
	for _, l := range c.lines {
		lines[l.id] = l.label()
	}
	rows := make([]memberChoice, 0, len(c.scenes))
	for n, sc := range c.scenes {
		line := lines[sc.defaultID]
		if line == "" {
			line = "未指定"
		}
		label := fmt.Sprintf("%s · 默认 %s · %d 条绑定", c.sceneLabel(sc), line, sc.bindings)
		rows = append(rows, memberChoice{sc.id, label, n + 1})
	}
	return rows
}

func (c catalog) sceneAllowed(op, id string) bool {
	if id == "" {
		return false
	}
	switch op {
	case "select":
		return true
	case "edit", "copy", "move":
		return !c.mappings[id].remote
	case "remove":
		return id != c.active && !c.mappings[id].remote
	}
	return false
}
