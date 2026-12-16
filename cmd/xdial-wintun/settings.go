package main

import "fmt"

type settingsPage int

const (
	settingsLines settingsPage = iota
	settingsGroups
	settingsRules
	settingsScenes
)

var settingsPages = [...]struct{ title, add, more string }{
	{"线路", "添加 VPN 线路", "线路管理　F3"},
	{"线路组", "添加线路组", "组管理　F5"},
	{"规则", "添加手动规则", "规则管理　F8"},
	{"场景", "添加场景", "场景管理　F2"},
}

// Ordinals always refer to the original catalog. Search results only hold
// display labels, so a list control never receives a server or account field.
func (c catalog) settingsRows(page settingsPage) []memberChoice {
	switch page {
	case settingsLines:
		rows := c.lineChoices()
		for i, l := range c.lines {
			if l.sourceOrdinal != 0 {
				l.source = l.sourceLabel()
			}
			rows[i].label = fmt.Sprintf("%s · %d 处引用", l.label(), l.refs)
			if l.remote {
				rows[i].label += " · 订阅只读"
			}
		}
		return rows
	case settingsGroups:
		return c.groupChoices()
	case settingsRules:
		rows := make([]memberChoice, 0, len(c.rules))
		for i, r := range c.rules {
			label := fmt.Sprintf("%s · %d 处引用", r.label, r.refs)
			if !r.editable {
				label += " · 只读"
			}
			rows = append(rows, memberChoice{r.id, label, i + 1})
		}
		return rows
	case settingsScenes:
		rows := c.sceneChoices()
		for i, r := range rows {
			if r.id == c.active {
				rows[i].label = "当前 · " + r.label
			}
		}
		return rows
	}
	return nil
}

type settingsSelection struct {
	page             settingsPage
	row              memberChoice
	primary, related string
	edit             bool
}

// Check both position and ID before opening an editor, even for identical names.
func (c catalog) settingsSelection(page settingsPage, row memberChoice, editable bool) (settingsSelection, bool) {
	s := settingsSelection{page: page, row: row}
	i := row.ordinal - 1
	if i < 0 || row.id == "" {
		return s, false
	}
	switch page {
	case settingsLines:
		if i >= len(c.lines) || c.lines[i].id != row.id {
			return s, false
		}
		l := c.lines[i]
		s.primary = "查看详情"
		if editable && l.kind == "vpn" && !l.remote {
			s.edit = true
			s.primary = "编辑线路"
		}
		s.related = "查看引用"
	case settingsGroups:
		if i >= len(c.groups) || c.groups[i].id != row.id {
			return s, false
		}
		s.primary = "查看成员"
		if editable && !c.groups[i].followed {
			s.primary = "管理成员"
		}
		s.related = "关联场景"
	case settingsRules:
		if i >= len(c.rules) || c.rules[i].id != row.id {
			return s, false
		}
		s.primary = "查看详情"
		if editable && c.rules[i].editable {
			s.edit = true
			s.primary = "编辑规则"
		}
		s.related = "引用场景"
	case settingsScenes:
		if i >= len(c.scenes) || c.scenes[i].id != row.id {
			return s, false
		}
		s.primary = "查看详情"
		if editable && !c.mappings[row.id].remote {
			s.edit = true
			s.primary = "编辑场景"
		}
		s.related = "规则映射"
	default:
		return s, false
	}
	return s, true
}
