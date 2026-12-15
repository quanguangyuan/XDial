package main

import (
	"strconv"
	"strings"
)

// Match a saved binding at its full F6 position. Rule IDs can repeat and
// the input may already exclude rows using the proposed outlet.
func (c catalog) filterMappings(sceneID string, all []memberChoice, query string) []memberChoice {
	if !strings.Contains(query, "=") {
		return filterNumberedRows(all, query, nil, false)
	}
	bindings := c.mappings[sceneID].bindings
	rules := make(map[string]string, len(c.rules))
	for i, r := range c.rules {
		rules[r.id] = "#" + strconv.Itoa(i+1)
	}
	lines := make(map[string]string, len(c.lines))
	for i, l := range c.lines {
		lines[l.id] = "#" + strconv.Itoa(i+1)
	}
	return filterCatalogRows(all, query, []string{"规则", "出口", "条件"}, func(row memberChoice, key, value string) bool {
		if value == "" || row.ordinal < 1 || row.ordinal > len(bindings) {
			return false
		}
		b := bindings[row.ordinal-1]
		if b.rule != row.id {
			return false
		}
		switch key {
		case "规则":
			return rules[b.rule] == value
		case "出口":
			return lines[b.line] == value
		case "条件":
			switch value {
			case "有":
				return b.conditions > 0
			case "无":
				return b.conditions == 0
			default:
				return strconv.Itoa(b.conditions) == value
			}
		}
		return false
	})
}
