package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

var errGroupCopyName = errors.New("线路组名称已存在，请换一个名称")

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

// Keep the original F5 number even when the line is in only a few groups.
func (c catalog) directMemberships(id string) []memberChoice {
	var rows []memberChoice
	for i, row := range c.groupChoices() {
		if slices.Contains(c.groups[i].members, id) {
			rows = append(rows, row)
		}
	}
	return rows
}

// A group can follow subscription membership and still allow a local choice.
func (c catalog) fixedDestinations(id string) ([]memberChoice, map[string]string) {
	rows := c.directMemberships(id)
	blocked := map[string]string{}
	for _, row := range rows {
		g := c.groups[row.ordinal-1]
		if !g.automatic && g.selected == id {
			blocked[g.id] = "已是固定出口"
		}
	}
	return rows, blocked
}

func (c catalog) fixedOutletDraft(target, group memberChoice) (catalogEdit, string, bool) {
	if target.ordinal < 1 || target.ordinal > len(c.lines) || group.ordinal < 1 || group.ordinal > len(c.groups) {
		return catalogEdit{}, "", false
	}
	l := c.lines[target.ordinal-1]
	g := c.groups[group.ordinal-1]
	pos := slices.Index(g.members, l.id)
	if l.id != target.id || g.id != group.id || !l.canStartScene() || !memberType(l.kind) || pos < 0 || !g.automatic && g.selected == l.id {
		return catalogEdit{}, "", false
	}
	prior := "原固定出口 · " + c.line(g.selected).label()
	if g.automatic {
		prior = "此组将从自动选择改为固定出口。"
	}
	next := fmt.Sprintf("新固定出口 · 第 %d 个成员 · F3 第 %d 条 · %s", pos+1, target.ordinal, l.label())
	return catalogEdit{op: "chooseMember", id: g.id, lineID: l.id}, c.outletReview(group.ordinal, g, prior+"\n"+next), true
}

func (c catalog) outletReview(number int, g groupRow, change string) string {
	interval := g.interval
	if g.invalidInterval {
		interval = "原间隔无效"
	} else if interval == "" {
		interval = "默认 3m"
	}
	address := "默认地址"
	if g.customURL {
		address = "自定义地址（已隐藏）"
	}
	return fmt.Sprintf("F5 第 %d 组 · %s\n%s\n\n%d 个成员 · %d 处直接引用\n%s\n测速间隔 · %s · %s\n保留成员顺序和测速参数，不切换场景或启动测速。确认保存？", number, groupTitle(c.line(g.id)), change, len(g.members), len(c.lineUses[g.id]), c.groupSceneImpact(g.id), interval, address)
}

// Resolve both numbers against the original catalog, even from a filtered member list.
func (c catalog) groupOutletDraft(groupID, memberID string) (catalogEdit, string, bool) {
	i := slices.IndexFunc(c.groups, func(g groupRow) bool { return g.id == groupID })
	if i < 0 {
		return catalogEdit{}, "", false
	}
	g := c.groups[i]
	if memberID != "" {
		j := slices.IndexFunc(c.lines, func(l lineRow) bool { return l.id == memberID })
		return c.fixedOutletDraft(memberChoice{id: memberID, ordinal: j + 1}, memberChoice{id: groupID, ordinal: i + 1})
	}
	if g.automatic || len(g.members) == 0 || c.memberChoices(g).containsDirect {
		return catalogEdit{}, "", false
	}
	prior := "原固定出口未指定"
	if pos := slices.Index(g.members, g.selected); pos >= 0 {
		prior = fmt.Sprintf("原固定出口 · 第 %d 个成员 · %s", pos+1, c.line(g.selected).label())
	}
	body := c.outletReview(i+1, g, prior+"\n改为自动选择，清除原固定出口。")
	return catalogEdit{op: "chooseMember", id: g.id}, body, true
}

// The written subset must match the order shown in the review. In particular,
// an empty selection must never fall through to a full copy.
func validGroupSelection(p *config.Profile, source, ids []string) bool {
	if len(ids) == 0 || len(ids) > len(source) {
		return false
	}
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id == "" || wanted[id] {
			return false
		}
		wanted[id] = true
	}
	for _, line := range p.Lines {
		if wanted[line.ID] && selectable(&line) && memberType(line.Type) {
			delete(wanted, line.ID)
		}
	}
	if len(wanted) > 0 {
		return false
	}
	for _, id := range source {
		if id == ids[0] {
			ids = ids[1:]
			if len(ids) == 0 {
				return true
			}
		}
	}
	return false
}

func (c catalog) groupSelectionOptions(g groupRow) memberOptions {
	opts := memberOptions{copyTo: "新本地组"}
	lines := make(map[string]lineRow, len(c.lines))
	for _, line := range c.lines {
		lines[line.id] = line
	}
	for i, id := range g.members {
		l := lines[id]
		r := memberChoice{id, l.label(), i + 1}
		if why := memberBlockReason(l, false, false); why != "" {
			r.label += " · " + why
			opts.blocked = append(opts.blocked, r)
		} else {
			opts.available = append(opts.available, r)
		}
	}
	return opts
}

func (c catalog) groupSelectionNote(g groupRow, ids []string) string {
	if g.automatic {
		return "保留自动选择，不启动测速。"
	}
	if slices.Contains(ids, g.selected) {
		return "保留固定出口 · " + c.line(g.selected).label()
	}
	return "未选原固定出口，新组使用首个所选成员 · " + c.line(ids[0]).label()
}

// F5 shows group numbers, but the shared scene editor expects the full F3
// ordinal. Resolve by stable ID, including groups with identical names.
func (c catalog) groupOutletChoice(id string) (memberChoice, bool) {
	for i, l := range c.lines {
		if l.id == id && l.canStartScene() && (l.kind == config.LineTypeSelector || l.kind == config.LineTypeURLTest) {
			return memberChoice{id, l.label(), i + 1}, true
		}
	}
	return memberChoice{}, false
}

func (c catalog) memberReplacementDraft(g groupRow, index int, target memberChoice) (catalogEdit, string, bool) {
	if g.followed || index < 0 || index >= len(g.members) || target.ordinal < 1 || target.ordinal > len(c.lines) || c.lines[target.ordinal-1].id != target.id {
		return catalogEdit{}, "", false
	}
	n := slices.IndexFunc(c.groups, func(row groupRow) bool { return row.id == g.id })
	if n < 0 || !slices.ContainsFunc(c.memberChoices(g).available, func(row memberChoice) bool { return row.id == target.id }) {
		return catalogEdit{}, "", false
	}
	old := g.members[index]
	body := fmt.Sprintf("F5 第 %d 组 · %s · 第 %d 个成员 · %s\n替换为 F3 第 %d 条 · %s\n\n%s\n其他成员位置不变，原线路或组仍保留。确认替换？", n+1, groupTitle(c.line(g.id)), index+1, c.line(old).label(), target.ordinal, c.line(target.id).label(), c.memberChangeImpact(g, []string{old}, true))
	return catalogEdit{op: "replaceMember", id: g.id, previousLineID: old, index: index, lineID: target.id}, body, true
}
