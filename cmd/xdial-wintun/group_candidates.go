package main

import (
	"slices"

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

type memberOptions struct {
	createGroup        bool
	fixedOnly          map[string]bool
	copyTo             string
	available, blocked []memberChoice
	containsDirect     bool
	removal, keepOne   bool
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
	children := map[string][]string{}
	var roots []string
	for _, g := range c.groups {
		children[g.id] = g.members
		if g.automatic {
			roots = append(roots, g.id)
		}
	}
	nested := membershipClosure(children, l.id)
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
		switch {
		case g.followed:
			blocked[g.id] = "订阅成员只读"
		case slices.Contains(g.members, l.id):
			blocked[g.id] = "已是成员"
		default:
			if why := memberBlockReason(l, nested[g.id], direct && automatic[g.id]); why != "" {
				blocked[g.id] = why
			}
		}
	}
	return c.groupChoices(), blocked
}
