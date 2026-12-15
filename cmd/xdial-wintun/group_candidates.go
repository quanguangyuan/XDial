package main

import (
	"fmt"

	"github.com/kafeifei/xdial/core/config"
)

// Walk membership edges, including unselected selector branches.
// A shared subgroup may have more than one automatic ancestor.
func membershipClosure(edges map[string][]string, seeds ...string) map[string]bool {
	seen := map[string]bool{}
	for len(seeds) > 0 {
		id := seeds[0]
		seeds = seeds[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		seeds = append(seeds, edges[id]...)
	}
	return seen
}

type memberFilter func([]memberChoice, string, map[string]bool, bool) []memberChoice

type memberOptions struct {
	intervalLabel              string
	fixGroups, automaticGroups bool
	replacement                string
	groupReplacement           bool
	sceneFilter, reorderFilter memberFilter
	transfer                   bool
	reorderTotal               int
	createGroup, appendGroup   bool
	fixedOnly                  map[string]bool
	copyTo                     string
	available, blocked         []memberChoice
	containsDirect             bool
	removal, keepOne           bool
}

// This is a menu preflight. The complete edited library still goes through
// core/config before any batch is committed.
func (c catalog) memberChoices(g groupRow) memberOptions {
	parents := map[string][]string{}
	for _, group := range c.groups {
		for _, id := range group.members {
			parents[id] = append(parents[id], group.id)
		}
	}
	ancestors := membershipClosure(parents, g.id)
	automatic := g.automatic
	for _, group := range c.groups {
		if group.automatic && ancestors[group.id] {
			automatic = true
			break
		}
	}
	direct := []string{"direct"}
	for _, l := range c.lines {
		if l.kind == config.LineTypeDirect {
			direct = append(direct, l.id)
		}
	}
	containsDirect := membershipClosure(parents, direct...)
	opts := memberOptions{containsDirect: containsDirect[g.id]}
	if g.id == "" {
		// F3 can still include Direct in a new fixed group.
		opts.createGroup = true
		opts.fixedOnly = containsDirect
	}
	if g.followed {
		return opts
	}
	used := map[string]bool{g.id: true}
	for _, id := range g.members {
		used[id] = true
	}
	for i, l := range c.lines {
		if used[l.id] {
			continue
		}
		reason := memberBlockReason(l, ancestors[l.id], automatic && containsDirect[l.id])
		row := memberChoice{l.id, l.label(), i + 1}
		if reason != "" {
			row.label += " · " + reason
			opts.blocked = append(opts.blocked, row)
		} else {
			if opts.fixedOnly[l.id] {
				row.label += " · 含直连，仅限固定组"
			}
			opts.available = append(opts.available, row)
		}
	}
	return opts
}

func memberBlockReason(l lineRow, cycle, autoDirect bool) string {
	reason := ""
	switch {
	case !l.enabled:
		reason = "线路已停用"
	case l.emptyGroup:
		reason = "请先添加组成员"
	case !memberType(l.kind):
		reason = "请直接绑定到场景"
	case cycle:
		reason = "会形成循环引用"
	case autoDirect:
		reason = "自动组及其子组不能包含直连"
	}
	return reason
}

// F3 fixes the member instead of the group. Traverse down the graph once
// for that member and once for all automatic roots, including inactive paths.
func (c catalog) memberDestinations(l lineRow) ([]memberChoice, map[string]string) {
	return c.batchDestinations([]string{l.id})
}

// Check the entire selection against every destination in one graph walk.
// Only the destination gains edges. A cycle exists if any selected line
// already reaches it, even along an unselected branch.
func (c catalog) batchDestinations(ids []string) ([]memberChoice, map[string]string) {
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id == "" || selected[id] {
			return nil, nil
		}
		selected[id] = true
	}
	valid := 0
	for _, l := range c.lines {
		if selected[l.id] && l.canStartScene() && memberType(l.kind) {
			valid++
		}
	}
	if valid == 0 || valid != len(ids) {
		blocked := map[string]string{}
		for _, g := range c.groups {
			blocked[g.id] = "包含不可用成员"
		}
		return c.groupChoices(), blocked
	}
	children := map[string][]string{}
	var roots []string
	for _, g := range c.groups {
		children[g.id] = g.members
		if g.automatic {
			roots = append(roots, g.id)
		}
	}
	nested := membershipClosure(children, ids...)
	automatic := membershipClosure(children, roots...)
	direct := nested["direct"]
	for _, line := range c.lines {
		if nested[line.id] && line.kind == config.LineTypeDirect {
			direct = true
			break
		}
	}
	blocked := map[string]string{}
	for _, g := range c.groups {
		duplicate := false
		for _, id := range g.members {
			if selected[id] {
				duplicate = true
				break
			}
		}
		switch {
		case g.followed:
			blocked[g.id] = "订阅成员只读"
		case duplicate:
			blocked[g.id] = "已是成员"
		case nested[g.id]:
			blocked[g.id] = "会形成循环引用"
		case direct && automatic[g.id]:
			blocked[g.id] = "自动组及其子组不能包含直连"
		}
	}
	return c.groupChoices(), blocked
}

func (c catalog) appendImpact(g groupRow, ids []string) string {
	note := "保留固定出口 · " + c.line(g.selected).label()
	if g.automatic {
		note = "保留自动选择，不启动测速。"
	} else if len(g.members) == 0 && len(ids) > 0 {
		note = "首个新成员将成为固定出口 · " + c.line(ids[0]).label()
	}
	return note + "\n" + c.groupSceneImpact(g.id)
}

func (c catalog) batchAppendReview(g groupRow, number int, all []memberChoice, ids []string) string {
	title := fmt.Sprintf("F5 第 %d 组 · %s\n按 F3 原顺序追加 %d 项，合计 %d 项。\n", number, groupTitle(c.line(g.id)), len(ids), len(g.members)+len(ids))
	return memberReviewList(title, all, ids) + "\n\n" + c.appendImpact(g, ids) + "\n确认全部加入？"
}
