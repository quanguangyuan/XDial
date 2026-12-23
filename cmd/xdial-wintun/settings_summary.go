package main

import (
	"fmt"
	"strings"
)

// Search and accessibility retain the complete original label. The visible
// columns use only projected names and counts, never endpoint details.
type settingsSummary struct {
	progress            *int
	name, detail, state string
	active, canToggle   bool
	// General settings rows: no leading icon, a dimmed switch when the
	// option is unavailable, and a chevron only on rows that open something.
	plain, dim, action, note bool
	// glyph is the scene's catalog icon, drawn in place of the page symbol.
	glyph rune
}

func (c catalog) compactRow(page settingsPage, row memberChoice, editable bool) (settingsSummary, bool) {
	if _, ok := c.settingsSelection(page, row, editable); !ok {
		return settingsSummary{}, false
	}
	i := row.ordinal - 1
	var v settingsSummary
	switch page {
	case settingsLines:
		l := c.lines[i]
		v.name = l.name
		v.detail = protocolTitle(l.kind)
		if l.kind == "group" {
			v.detail = "线路组"
		}
		v.active = l.enabled
		v.canToggle = c.settingsQuick(page, row, editable).op != ""
		switch {
		case !l.enabled:
			v.state = "已停用"
		case l.remote:
			v.state = "订阅"
		case l.id == "direct":
			v.state = "内置"
		default:
			v.state = "本地"
		}
	case settingsGroups:
		g := c.groups[i]
		v.name = c.line(g.id).name
		v.detail = tr(fmt.Sprintf("%d 条线路", len(g.members)), fmt.Sprintf("%d lines", len(g.members)))
		v.state = "手动选择"
		if g.automatic {
			v.state = "自动选择"
		}
		if len(g.members) == 0 {
			v.state = "待添加"
		}
	case settingsRules:
		r := c.rules[i]
		v.name = r.name
		v.detail = tr(fmt.Sprintf("%d 处引用", r.refs), fmt.Sprintf("%d references", r.refs))
		v.state = "已停用"
		if r.enabled {
			v.state = "已启用"
		}
	case settingsScenes:
		sc := c.scenes[i]
		v.name = sc.name
		v.glyph = sc.sceneIcon().glyph
		v.detail = tr(fmt.Sprintf("%d 条规则", sc.bindings), fmt.Sprintf("%d rules", sc.bindings))
		v.state = c.line(sc.defaultID).name
		v.active = sc.id == c.active
		if v.active {
			v.state = "当前"
		}
	}
	if v.name == "" {
		v.name = settingsPages[page].title + fmt.Sprint(" ", row.ordinal)
	}
	return v, true
}

// Search results carry a coverage prefix that is absent in a normal list.
func (v *settingsSummary) sceneCoverage(label string) {
	first, rest, ok := strings.Cut(label, " · ")
	if !ok {
		return
	}
	if first == "部分覆盖" || first == "全部覆盖" {
		v.detail = first
		label = rest
	} else {
		v.detail = first
	}
	if strings.HasPrefix(label, "VPN 候选 ") {
		ratio, _, _ := strings.Cut(strings.TrimPrefix(label, "VPN 候选 "), " · ")
		v.detail = ratio + " 覆盖"
	}
}
