package main

import "fmt"

type accountLine struct {
	label     string
	selection systemSelection
}

// Row zero always restores the original F1 behavior, even if the scene
// has no eligible gateway. Keep F3 ordinals and identities across filtering.
func (c catalog) accountLines(sample bool) []accountLine {
	if sample {
		return nil
	}
	current := c.systemSelection(false)
	first := "手动输入服务器"
	if current.line != "" {
		label, _ := c.cardLine(current.line)
		first = "跟随场景 · " + label
	}
	rows := []accountLine{{first, current}}
	for i, line := range c.lines {
		if line.id == "" || line.id == current.line || !line.usable() || !validVPNServer(line.server) {
			continue
		}
		rows = append(rows, accountLine{fmt.Sprintf("仅本次 · F3 #%d · %s", i+1, previewLabel(line.name)), systemSelection{revision: c.revision, scene: c.active, line: line.id, server: line.server, temporary: true}})
	}
	if len(rows) == 1 {
		return nil
	}
	return rows
}
