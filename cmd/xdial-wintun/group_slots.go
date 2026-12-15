package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

type groupSlot struct {
	index     int
	selected  string
	automatic bool
}

// Only the detached group array changes until every selected slot checks out.
func editAcrossGroups(root editObject, p *config.Profile, src editSources, e catalogEdit) (string, error) {
	var groups []editObject
	automatic := e.op == "automaticGroups"
	removing := e.op == "removeAcrossGroups"
	fixing := e.op == "fixAcrossGroups"
	memberID := e.previousLineID
	if fixing {
		memberID = e.lineID
	}
	candidate := p.FindLine(e.lineID)
	if len(e.groupSlots) == 0 || (!automatic && (memberID == "" || (!removing && !selectable(candidate)))) || json.Unmarshal(root["groups"], &groups) != nil {
		return "", errChanged
	}
	changed := 0
	for _, group := range groups {
		var id string
		if json.Unmarshal(group["id"], &id) != nil {
			return "", errChanged
		}
		slot, ok := e.groupSlots[id]
		if !ok {
			continue
		}
		line := p.FindLine(id)
		if line == nil || !line.IsGroup() || (!fixing && !automatic && src.followed(id)) || slot.automatic != (line.Type == config.LineTypeURLTest) {
			return "", errChanged
		}
		selected := line.GroupDefault
		if !slot.automatic && selected == "" && len(line.GroupMembers) > 0 {
			selected = line.GroupMembers[0]
		}
		if automatic {
			if slot.automatic || selected == "" {
				return "", errChanged
			}
			memberID = selected
		}
		if selected != slot.selected || slot.index < 0 || slot.index >= len(line.GroupMembers) || line.GroupMembers[slot.index] != memberID {
			return "", errChanged
		}
		e.index = slot.index
		if automatic {
			group["type"] = editJSON(config.LineTypeURLTest)
			delete(group, "group_default")
		} else if fixing {
			// A followed group permits local selection, never a membership rewrite.
			if !memberType(candidate.Type) || (!slot.automatic && selected == memberID) {
				return "", errChanged
			}
			group["type"] = editJSON(config.LineTypeSelector)
			group["group_default"] = editJSON(memberID)
		} else if removing {
			referenced := len(line.GroupMembers) == 1 && editReferenced(p, src.Profiles, id)
			if err := patchGroupRemoval(group, line, []string{e.previousLineID}, referenced); err != nil {
				return "", err
			}
		} else if err := patchGroupSlot(group, line, candidate, e); err != nil {
			return "", err
		}
		changed++
	}
	if changed != len(e.groupSlots) {
		return "", errChanged
	}
	root["groups"] = editJSON(groups)
	return checkedResources(root)
}

func (c catalog) groupSlotOptions(old string, target memberChoice) memberOptions {
	opts := memberOptions{groupReplacement: true, replacement: fmt.Sprintf("F3 #%d · %s", target.ordinal, target.label)}
	rows, blocked := c.memberDestinations(c.line(target.id))
	for i, row := range rows {
		g := c.groups[i]
		pos := slices.Index(g.members, old)
		if pos < 0 {
			continue
		}
		row.label += fmt.Sprintf(" · 第 %d 个成员", pos+1)
		if why := blocked[g.id]; why != "" {
			if !g.followed {
				row.label += " · " + why
			}
			opts.blocked = append(opts.blocked, row)
		} else {
			opts.available = append(opts.available, row)
		}
	}
	return opts
}

func (c catalog) groupSlotDraft(old, target memberChoice, ids []string) (catalogEdit, []string, bool) {
	for _, row := range []memberChoice{old, target} {
		if row.ordinal < 1 || row.ordinal > len(c.lines) || c.lines[row.ordinal-1].id != row.id {
			return catalogEdit{}, nil, false
		}
	}
	selected := map[string]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	e := catalogEdit{op: "replaceAcrossGroups", previousLineID: old.id, lineID: target.id, groupSlots: map[string]groupSlot{}}
	var pages []string
	for _, row := range c.groupSlotOptions(old.id, target).available {
		if !selected[row.id] {
			continue
		}
		g := c.groups[row.ordinal-1]
		pos := slices.Index(g.members, old.id)
		e.groupSlots[g.id] = groupSlot{pos, g.selected, g.automatic}
		page := fmt.Sprintf("F5 第 %d 组 · %s · 第 %d 个成员\n原成员 F3 #%d · %s\n新成员 F3 #%d · %s\n%s", row.ordinal, reviewLabel(groupTitle(c.line(g.id))), pos+1, old.ordinal, reviewLabel(old.label), target.ordinal, reviewLabel(target.label), c.memberChangeImpact(g, []string{old.id}, true))
		lines := strings.Split(page, "\n")
		for i := 3; i < len(lines); i++ {
			lines[i] = reviewLabel(lines[i])
		}
		pages = append(pages, strings.Join(lines, "\n"))
	}
	if len(ids) == 0 || len(e.groupSlots) != len(ids) {
		return catalogEdit{}, nil, false
	}
	return e, pages, true
}

func (c catalog) groupRemovalOptions(old memberChoice) memberOptions {
	opts := memberOptions{removal: true, replacement: fmt.Sprintf("F3 #%d · %s", old.ordinal, old.label)}
	rows, blocked := c.removalDestinations(old.id)
	for _, row := range rows {
		if why := blocked[row.id]; why != "" {
			if !c.groups[row.ordinal-1].followed {
				row.label += " · " + why
			}
			opts.blocked = append(opts.blocked, row)
		} else {
			opts.available = append(opts.available, row)
		}
	}
	return opts
}

func (c catalog) groupRemovalDraft(old memberChoice, ids []string) (catalogEdit, []string, bool) {
	selected := map[string]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	e := catalogEdit{op: "removeAcrossGroups", previousLineID: old.id, groupSlots: map[string]groupSlot{}}
	var pages []string
	for _, row := range c.groupRemovalOptions(old).available {
		if !selected[row.id] {
			continue
		}
		if old.ordinal < 1 || old.ordinal > len(c.lines) || c.lines[old.ordinal-1].id != old.id || !memberType(c.lines[old.ordinal-1].kind) {
			return catalogEdit{}, nil, false
		}
		g := c.groups[row.ordinal-1]
		pos := slices.Index(g.members, old.id)
		e.groupSlots[g.id] = groupSlot{pos, g.selected, g.automatic}
		page := []string{fmt.Sprintf("F5 第 %d 组 · %s", row.ordinal, reviewLabel(groupTitle(c.line(g.id)))), fmt.Sprintf("移除第 %d 个成员，保留 %d 项", pos+1, len(g.members)-1), fmt.Sprintf("F3 #%d · %s", old.ordinal, reviewLabel(old.label))}
		for _, line := range strings.Split(c.memberChangeImpact(g, []string{old.id}, false), "\n") {
			page = append(page, reviewLabel(line))
		}
		pages = append(pages, strings.Join(page, "\n"))
	}
	if len(ids) == 0 || len(e.groupSlots) != len(ids) {
		return catalogEdit{}, nil, false
	}
	return e, pages, true
}

func (c catalog) fixedGroupOptions(target memberChoice) memberOptions {
	opts := memberOptions{fixGroups: true, replacement: fmt.Sprintf("F3 #%d · %s", target.ordinal, target.label)}
	rows, blocked := c.fixedDestinations(target.id)
	for _, row := range rows {
		if why := blocked[row.id]; why != "" {
			row.label += " · " + why
			opts.blocked = append(opts.blocked, row)
		} else {
			opts.available = append(opts.available, row)
		}
	}
	return opts
}

func (c catalog) fixedGroupDraft(target memberChoice, ids []string) (catalogEdit, []string, bool) {
	selected := map[string]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	e := catalogEdit{op: "fixAcrossGroups", lineID: target.id, groupSlots: map[string]groupSlot{}}
	var pages []string
	for _, row := range c.fixedGroupOptions(target).available {
		if !selected[row.id] {
			continue
		}
		_, body, ok := c.fixedOutletDraft(target, row)
		if !ok {
			return catalogEdit{}, nil, false
		}
		g := c.groups[row.ordinal-1]
		e.groupSlots[g.id] = groupSlot{slices.Index(g.members, target.id), g.selected, g.automatic}
		var page []string
		for _, line := range strings.Split(strings.TrimSuffix(body, "确认保存？"), "\n") {
			if line != "" {
				page = append(page, reviewLabel(line))
			}
		}
		if g.followed {
			page = append(page, "仅更改本地出口选择，订阅成员不变。")
		}
		pages = append(pages, strings.Join(page, "\n"))
	}
	if len(ids) == 0 || len(e.groupSlots) != len(ids) {
		return catalogEdit{}, nil, false
	}
	return e, pages, true
}

// Traverse every branch once, including unselected members of fixed groups.
func (c catalog) automaticGroupOptions() memberOptions {
	parents := map[string][]string{}
	for _, g := range c.groups {
		for _, id := range g.members {
			parents[id] = append(parents[id], g.id)
		}
	}
	direct := []string{"direct"}
	for _, l := range c.lines {
		if l.kind == config.LineTypeDirect {
			direct = append(direct, l.id)
		}
	}
	blocked := membershipClosure(parents, direct...)
	opts := memberOptions{automaticGroups: true}
	for i, row := range c.groupChoices() {
		g := c.groups[i]
		switch {
		case g.automatic:
			row.label += " · 已自动选择"
		case len(g.members) == 0:
			row.label += " · 请先添加成员"
		case blocked[g.id]:
			row.label += " · 含直连，不能自动选择"
		default:
			opts.available = append(opts.available, row)
			continue
		}
		opts.blocked = append(opts.blocked, row)
	}
	return opts
}

func (c catalog) automaticGroupDraft(ids []string) (catalogEdit, []string, bool) {
	selected := map[string]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	e := catalogEdit{op: "automaticGroups", groupSlots: map[string]groupSlot{}}
	var pages []string
	for _, row := range c.automaticGroupOptions().available {
		if !selected[row.id] {
			continue
		}
		g := c.groups[row.ordinal-1]
		pos := slices.Index(g.members, g.selected)
		if pos < 0 {
			return catalogEdit{}, nil, false
		}
		e.groupSlots[g.id] = groupSlot{pos, g.selected, false}
		prior := fmt.Sprintf("原固定出口 · 第 %d 个成员 · %s", pos+1, c.line(g.selected).label())
		body := c.outletReview(row.ordinal, g, prior+"\n改为自动选择，清除原固定出口。")
		var page []string
		for _, line := range strings.Split(strings.TrimSuffix(body, "确认保存？"), "\n") {
			if line != "" {
				page = append(page, reviewLabel(line))
			}
		}
		if g.followed {
			page = append(page, "只改本地选择，订阅成员不变。")
		}
		pages = append(pages, strings.Join(page, "\n"))
	}
	if len(ids) == 0 || len(e.groupSlots) != len(ids) {
		return catalogEdit{}, nil, false
	}
	return e, pages, true
}
