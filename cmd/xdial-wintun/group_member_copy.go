package main

import "fmt"

// Keep the source order and numbering, but use the destination's eligibility
// rules, including indirect restrictions from automatic parent groups.
func (c catalog) copyChoices(from, to groupRow, number int) (memberOptions, int) {
	if from.id == to.id || to.followed || number < 1 || number > len(c.groups) || c.groups[number-1].id != to.id {
		return memberOptions{}, 0
	}
	opts := memberOptions{copyTo: fmt.Sprintf("第 %d 组 · %s", number, groupTitle(c.line(to.id)))}
	choices := c.memberChoices(to)
	eligible := map[string]string{}
	blocked := map[string]string{}
	for _, r := range choices.available {
		eligible[r.id] = r.label
	}
	for _, r := range choices.blocked {
		blocked[r.id] = r.label
	}
	existing := make(map[string]bool, len(to.members))
	for _, id := range to.members {
		existing[id] = true
	}
	for _, line := range c.lines {
		if existing[line.id] {
			blocked[line.id] = line.label() + " · 目标组已有"
		}
	}
	blocked[to.id] = groupTitle(c.line(to.id)) + " · 不能加入目标组自身"
	duplicates := 0
	for i, id := range from.members {
		if label, ok := eligible[id]; ok {
			opts.available = append(opts.available, memberChoice{id, label, i + 1})
			continue
		}
		label, exists := blocked[id]
		if !exists {
			label = "成员不可用"
		}
		if existing[id] {
			duplicates++
		}
		opts.blocked = append(opts.blocked, memberChoice{id, label, i + 1})
	}
	return opts, duplicates
}

func (c catalog) copyReview(from, to groupRow, opts memberOptions, duplicates int, ids []string) string {
	note := "保留固定出口 · " + c.line(to.selected).label()
	if to.automatic {
		note = "保留自动选择，不启动测速。"
	} else if len(to.members) == 0 && len(ids) > 0 {
		note = "首个新成员将成为固定出口 · " + c.line(ids[0]).label()
	}
	title := fmt.Sprintf("从“%s”按原顺序追加 %d 项到%s，源组不变。\n目标组已有 %d 项重复，另有 %d 项不可复制。\n%s\n确认复制以下成员？\n", groupTitle(c.line(from.id)), len(ids), opts.copyTo, duplicates, len(opts.blocked)-duplicates, note)
	return memberReviewList(title, opts.available, ids)
}
