package main

import "fmt"

// The two lists have separate numbering. Never renumber a filtered subset.
func (c catalog) sourceResources(id string, rules bool) []memberChoice {
	if id == "" {
		return nil
	}
	var rows []memberChoice
	if rules {
		for i, r := range c.rules {
			if c.ruleSources[r.id] == id {
				label := fmt.Sprintf("F8 #%d · %s · %s · %d 处引用", i+1, r.label, r.summary, r.refs)
				rows = append(rows, memberChoice{r.id, label, i + 1})
			}
		}
	} else {
		for i, l := range c.lines {
			if c.lineSources[l.id] == id {
				label := fmt.Sprintf("F3 #%d · %s · %d 处直接引用", i+1, l.label(), l.refs)
				rows = append(rows, memberChoice{l.id, label, i + 1})
			}
		}
	}
	return rows
}
