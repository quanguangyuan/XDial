package main

import "github.com/kafeifei/xdial/core/config"

// Walk reverse membership edges, including unselected selector branches.
// A shared subgroup may have more than one automatic ancestor.
func parentClosure(parents map[string][]string, seeds ...string) map[string]bool {
	seen := map[string]bool{}
	for len(seeds) > 0 {
		id := seeds[0]
		seeds = seeds[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		seeds = append(seeds, parents[id]...)
	}
	return seen
}

type memberOptions struct {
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
	ancestors := parentClosure(parents, g.id)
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
	containsDirect := parentClosure(parents, direct...)
	opts := memberOptions{containsDirect: containsDirect[g.id]}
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
		reason := ""
		switch {
		case !l.enabled:
			reason = "线路已停用"
		case l.emptyGroup:
			reason = "请先添加组成员"
		case !memberType(l.kind):
			reason = "请直接绑定到场景"
		case ancestors[l.id]:
			reason = "会形成循环引用"
		case automatic && containsDirect[l.id]:
			reason = "自动组及其子组不能包含直连"
		}
		row := memberChoice{l.id, l.label(), i + 1}
		if reason != "" {
			row.label += " · " + reason
			opts.blocked = append(opts.blocked, row)
		} else {
			opts.available = append(opts.available, row)
		}
	}
	return opts
}
