package main

import "fmt"

const referencePageSize = 12

func (u lineUse) inScene(id string) bool {
	return id != "" && u.owner == id && (u.kind == "mapping" || u.kind == "default")
}

// A scene can use the same outlet more than once. Only the original ordinal
// identifies the exact use after filtering, even if two labels are identical.
func (c catalog) pickReference(title, emptyLabel string, uses []lineUse, current func() bool, menu func([]menuItem) int, search func(string) string, details ...string) lineUse {
	all := c.referenceChoices(uses)
	// Rebuild both sets only on a new search, not on every page turn.
	filter := func(query string) ([]memberChoice, []memberChoice) {
		matches := all
		if query != "" {
			matches = filterMembers(all, query, nil, false)
		}
		var active []memberChoice
		for _, r := range matches {
			if uses[r.ordinal-1].inScene(c.active) {
				active = append(active, r)
			}
		}
		return matches, active
	}
	query := ""
	matches, active := filter(query)
	activeOnly := false
	offset, savedOffset := 0, 0
	for current() {
		rows := matches
		items := []menuItem{{title: title, disabled: true}, {title: "返回"}}
		if len(all) > 0 {
			items = append(items, menuItem{title: fmt.Sprintf("搜索引用…（%d/%d）", len(matches), len(all))}, menuItem{title: "清除搜索", disabled: query == ""})
		}
		for _, line := range details {
			items = append(items, menuItem{title: line, disabled: true})
		}
		nav := len(items)
		if len(all) > referencePageSize {
			if activeOnly {
				rows = active
			}
			items = append(items, menuItem{title: fmt.Sprintf("仅看当前场景（%d 处）", len(active)), checked: activeOnly, disabled: len(active) == 0 && !activeOnly})
			if len(rows) > referencePageSize {
				items = append(items, menuItem{title: "上一页", disabled: offset == 0},
					menuItem{title: fmt.Sprintf("下一页（当前 %d/%d）", offset/referencePageSize+1, (len(rows)+referencePageSize-1)/referencePageSize), disabled: offset+referencePageSize >= len(rows)})
			}
		}
		start := len(items)
		page := rows[offset:min(offset+referencePageSize, len(rows))]
		for _, r := range page {
			u := uses[r.ordinal-1]
			items = append(items, menuItem{title: r.label, disabled: u.kind == "", checked: u.inScene(c.active)})
		}
		if len(rows) == 0 {
			empty := "没有匹配的引用"
			if len(all) == 0 {
				empty = emptyLabel
			} else if activeOnly {
				empty = "当前场景没有匹配的引用，可取消仅看当前场景"
			}
			items = append(items, menuItem{title: empty, disabled: true})
		}
		i := menu(items)
		if !current() || i < 2 || i >= len(items) || items[i].disabled {
			break
		}
		if i >= start {
			return uses[page[i-start].ordinal-1]
		}
		switch i {
		case 2, 3:
			next := ""
			if i == 2 {
				next = search(query)
			}
			if next != query {
				query = next
				matches, active = filter(query)
				offset, savedOffset = 0, 0
			}
		case nav:
			activeOnly = !activeOnly
			if activeOnly {
				savedOffset, offset = offset, 0
			} else {
				offset = savedOffset
			}
		case nav + 1:
			offset -= referencePageSize
		case nav + 2:
			offset += referencePageSize
		}
	}
	return lineUse{}
}
