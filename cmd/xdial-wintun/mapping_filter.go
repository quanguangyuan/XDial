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
	rules, lines := c.mappingNumbers()
	source := c.savedVPN(c.scene(sceneID))
	usable := source.lineID != "" && c.line(source.lineID).usable()
	return filterCatalogRows(all, query, []string{"规则", "出口", "条件", "单目标"}, func(row memberChoice, key, value string) bool {
		if value == "" || row.ordinal < 1 || row.ordinal > len(bindings) {
			return false
		}
		b := bindings[row.ordinal-1]
		if b.rule != row.id {
			return false
		}
		switch key {
		case "单目标":
			if source.mapping == 0 || b.line != source.lineID {
				return false
			}
			if value == "重复" {
				return row.ordinal > source.mapping
			}
			return row.ordinal == source.mapping && (value == "来源" || value == "可拨" && usable || value == "不可拨" && !usable)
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

// The reorder picker keys each row by position because rule IDs can repeat.
// Only accept an ordered subset of the exact rows shown in this revision.
func mappingReorderScope(all, keyed, scope []memberChoice) []memberChoice {
	if len(all) != len(keyed) {
		return nil
	}
	movable := make([]memberChoice, 0, len(scope))
	previous := 0
	for _, row := range scope {
		if row.ordinal <= previous || row.ordinal > len(all) || all[row.ordinal-1] != row {
			return nil
		}
		movable = append(movable, keyed[row.ordinal-1])
		previous = row.ordinal
	}
	return movable
}

// Reordering keys rows by original position. Evaluate fields on the saved
// bindings and intersect by ordinal so repeated rule IDs stay independent.
func (c catalog) mappingPositionFilter(sceneID string, original []memberChoice) memberFilter {
	return func(rows []memberChoice, query string, chosen map[string]bool, only bool) []memberChoice {
		if !strings.Contains(query, "=") {
			return filterNumberedRows(rows, query, chosen, only)
		}
		wanted := map[int]bool{}
		for _, row := range c.filterMappings(sceneID, original, query) {
			wanted[row.ordinal] = true
		}
		return matchingRows(rows, nil, wanted, chosen, only)
	}
}

// Both F6 labels and field filters use the unfiltered F8 and F3 lists.
func (c catalog) mappingNumbers() (map[string]string, map[string]string) {
	rules := make(map[string]string, len(c.rules))
	for i, r := range c.rules {
		rules[r.id] = "#" + strconv.Itoa(i+1)
	}
	return rules, c.lineNumbers()
}
