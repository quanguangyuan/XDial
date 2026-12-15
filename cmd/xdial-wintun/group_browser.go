package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

var errGroupCopyName = errors.New("请为副本填写不同的线路组名称")

func (c catalog) groupCopyName(id string) string {
	used := make(map[string]bool, len(c.groups))
	for _, l := range c.lines {
		if l.kind == config.LineTypeSelector || l.kind == config.LineTypeURLTest {
			used[strings.ToLower(l.name)] = true
		}
	}
	return suggestedCopyName(c.line(id).name, used)
}

func suggestedCopyName(original string, used map[string]bool) string {
	base := original + " 副本"
	name := base
	for i := 2; used[strings.ToLower(name)]; i++ {
		name = fmt.Sprintf("%s %d", base, i)
	}
	return name
}

func groupTitle(l lineRow) string {
	title := l.name
	if l.source != "" {
		title += " · 来源 " + l.source
	}
	if !l.enabled {
		title += " · 已停用"
	}
	return title
}

func (c catalog) groupChoices() []memberChoice {
	lines := make(map[string]lineRow, len(c.lines))
	for _, l := range c.lines {
		lines[l.id] = l
	}
	rows := make([]memberChoice, 0, len(c.groups))
	for i, g := range c.groups {
		mode := "固定出口未指定"
		switch {
		case len(g.members) == 0:
			mode = "空组 · 待添加成员"
		case g.automatic:
			mode = "自动选择"
		case lines[g.selected].id != "":
			mode = "固定 · " + lines[g.selected].label()
		}
		title := groupTitle(lines[g.id])
		if g.followed {
			title += " · 订阅成员只读"
		}
		rows = append(rows, memberChoice{g.id, fmt.Sprintf("%s · %d 项 · %s", title, len(g.members), mode), i + 1})
	}
	return rows
}
