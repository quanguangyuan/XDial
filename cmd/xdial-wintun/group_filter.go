package main

import (
	"slices"
	"strings"
)

func (c catalog) groupBrowserRows() []memberChoice {
	rows := c.groupChoices()
	for i, g := range c.groups {
		address := "默认地址"
		if g.customURL {
			address = "自定义地址"
		}
		rows[i].label += " · " + intervalState{g.interval, g.invalidInterval}.label() + " · " + address
	}
	return rows
}

// Structured predicates read projected fields rather than matching words
// inside names. Only URL presence is included in the projection.
func (g groupRow) matchesGroupField(key, value string) bool {
	switch key {
	case "模式":
		if len(g.members) == 0 {
			return value == "空组"
		}
		if g.automatic {
			return value == "自动"
		}
		return value == "固定"
	case "地址":
		return value == "自定义" && g.customURL || value == "默认" && !g.customURL
	case "间隔":
		if g.invalidInterval {
			return value == "无效"
		}
		if g.interval == "" {
			return value == "默认" || value == "3m"
		}
		return value == g.interval
	}
	return false
}

func (c catalog) filterGroups(all []memberChoice, query string) []memberChoice {
	return filterCatalogRows(all, query, []string{"模式", "地址", "间隔"}, func(row memberChoice, key, value string) bool {
		return c.groups[row.ordinal-1].matchesGroupField(key, value)
	})
}

func filterCatalogRows(all []memberChoice, query string, keys []string, matches func(memberChoice, string, string) bool) []memberChoice {
	wanted, words := numberedQuery(strings.Fields(strings.ToLower(query)))
	var text []string
	var fields [][2]string
	for _, word := range words {
		key, value, ok := strings.Cut(word, "=")
		if ok && slices.Contains(keys, key) {
			fields = append(fields, [2]string{key, value})
		} else {
			text = append(text, word)
		}
	}
	rows := matchingRows(all, text, wanted, nil, false)
	result := rows[:0]
	for _, row := range rows {
		match := true
		for _, field := range fields {
			if !matches(row, field[0], field[1]) {
				match = false
				break
			}
		}
		if match {
			result = append(result, row)
		}
	}
	return result
}

// A second search (including clearing it) must not widen the F3 or F5 selection.
// Keep the original catalog for graph validation and stable ordinals.
func scopeGroupOptions(opts memberOptions, rows []memberChoice) memberOptions {
	allowed := map[string]int{}
	for _, row := range rows {
		allowed[row.id] = row.ordinal
	}
	restrict := func(all []memberChoice) []memberChoice {
		var out []memberChoice
		for _, r := range all {
			if r.ordinal > 0 && allowed[r.id] == r.ordinal {
				out = append(out, r)
			}
		}
		return out
	}
	opts.available = restrict(opts.available)
	opts.blocked = restrict(opts.blocked)
	return opts
}
