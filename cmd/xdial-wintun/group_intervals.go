package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

// Invalid imported values stay out of menu text and drafts.
type intervalState struct {
	value   string
	invalid bool
}

func (v intervalState) label() string {
	if v.invalid {
		return "原间隔无效"
	}
	if v.value == "" {
		return "默认 3m"
	}
	return v.value
}

func updateGroupIntervals(root editObject, p *config.Profile, e catalogEdit) (string, error) {
	var groups []editObject
	if len(e.groupIntervals) == 0 || e.timing.action != keepTestURL || e.timing.address != "" || !validTestInterval(e.timing.interval) || json.Unmarshal(root["groups"], &groups) != nil {
		return "", errChanged
	}
	changed := 0
	for _, g := range groups {
		var id string
		if json.Unmarshal(g["id"], &id) != nil {
			return "", errChanged
		}
		old, ok := e.groupIntervals[id]
		if !ok {
			continue
		}
		line := p.FindLine(id)
		if line == nil || !line.IsGroup() || old.invalid == validTestInterval(line.GroupInterval) || (!old.invalid && old.value != line.GroupInterval) || line.GroupInterval == e.timing.interval {
			return "", errChanged
		}
		if err := e.timing.patch(g); err != nil {
			return "", err
		}
		changed++
	}
	if changed != len(e.groupIntervals) {
		return "", errChanged
	}
	root["groups"] = editJSON(groups)
	return checkedResources(root)
}

func (c catalog) intervalOptions(value string) memberOptions {
	opts := memberOptions{intervalLabel: intervalState{value: value}.label()}
	for i, row := range c.groupChoices() {
		g := c.groups[i]
		old := intervalState{g.interval, g.invalidInterval}
		row.label += " · " + old.label()
		if !old.invalid && old.value == value {
			row.label += " · 间隔相同"
			opts.blocked = append(opts.blocked, row)
		} else {
			opts.available = append(opts.available, row)
		}
	}
	return opts
}

func (c catalog) intervalDraft(value string, ids []string) (catalogEdit, []string, bool) {
	value = strings.TrimSpace(value)
	if len(ids) == 0 || !validTestInterval(value) {
		return catalogEdit{}, nil, false
	}
	selected := map[string]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	e := catalogEdit{op: "groupIntervals", timing: groupTiming{interval: value}, groupIntervals: map[string]intervalState{}}
	opts := c.intervalOptions(value)
	var pages []string
	for _, row := range opts.available {
		if !selected[row.id] {
			continue
		}
		g := c.groups[row.ordinal-1]
		old := intervalState{g.interval, g.invalidInterval}
		e.groupIntervals[g.id] = old
		mode := "固定出口不变，自动选择时生效。"
		if g.automatic {
			mode = "保留自动选择。"
		}
		address := "保留默认地址"
		if g.customURL {
			address = "保留自定义地址（已隐藏）"
		}
		pages = append(pages, fmt.Sprintf("F5 第 %d 组 · %s\n原间隔 · %s\n新间隔 · %s\n%s\n%s", row.ordinal, reviewLabel(groupTitle(c.line(g.id))), old.label(), opts.intervalLabel, mode, address))
	}
	if len(e.groupIntervals) != len(ids) {
		return catalogEdit{}, nil, false
	}
	return e, pages, true
}
