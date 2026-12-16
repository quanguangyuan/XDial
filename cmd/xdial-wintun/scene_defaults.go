package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

// Check every pinned fallback before writing the scenario array back once.
func updateSceneDefaults(root editObject, p *config.Profile, src editSources, e catalogEdit) (string, error) {
	var scenes []editObject
	if len(e.sceneDefaults) == 0 || !selectable(p.FindLine(e.lineID)) || json.Unmarshal(root["scenarios"], &scenes) != nil || len(scenes) != len(p.Scenarios) {
		return "", errChanged
	}
	changed := 0
	for i, sc := range p.Scenarios {
		old, ok := e.sceneDefaults[sc.ID]
		if !ok {
			continue
		}
		var id string
		if sc.ID == "" || src.remote(src.ScenarioSources[sc.ID]) || sc.DefaultSubscriptionID != "" || old != sc.DefaultLineID || old == e.lineID || json.Unmarshal(scenes[i]["id"], &id) != nil || id != sc.ID {
			return "", errChanged
		}
		scenes[i]["default_line_id"] = editJSON(e.lineID)
		changed++
	}
	if changed != len(e.sceneDefaults) {
		return "", errChanged
	}
	root["scenarios"] = editJSON(scenes)
	return checkedResources(root)
}

// Filter within the eligibility partition. A blocked row can explain a
// match but must never be added to the editable set by a new search.
func (c catalog) filterSceneDefaults(rows []memberChoice, query string, chosen map[string]bool, selectedOnly bool) []memberChoice {
	if selectedOnly {
		rows = matchingRows(rows, nil, nil, chosen, true)
	}
	if strings.TrimSpace(query) == "" {
		return rows
	}
	return c.filterScenes(rows, query)
}

func (c catalog) sceneDefaultOptions(target memberChoice) memberOptions {
	opts := memberOptions{sceneFilter: c.filterSceneDefaults, replacement: fmt.Sprintf("F3 #%d · %s", target.ordinal, target.label)}
	for i, row := range c.sceneChoices() {
		sc := c.scenes[i]
		if sc.id == c.active {
			row.label = "当前场景 · " + row.label
		}
		switch {
		case c.mappings[sc.id].remote: // sceneLabel already marks subscriptions read-only.
		case sc.subscriptionDefault:
			row.label += " · 订阅默认出口只读"
		case sc.defaultID == target.id:
			row.label += " · 出口相同"
		default:
			opts.available = append(opts.available, row)
			continue
		}
		opts.blocked = append(opts.blocked, row)
	}
	return opts
}

func (c catalog) sceneDefaultDraft(target memberChoice, ids []string) (catalogEdit, outletReview, bool) {
	if len(ids) == 0 || target.ordinal < 1 || target.ordinal > len(c.lines) || c.lines[target.ordinal-1].id != target.id {
		return catalogEdit{}, outletReview{}, false
	}
	e := catalogEdit{op: "defaultOutlets", lineID: target.id, sceneDefaults: map[string]string{}}
	var review outletReview
	numbers := make(map[string]int, len(c.scenes))
	for i, sc := range c.scenes {
		numbers[sc.id] = i + 1
	}
	for _, id := range ids {
		single, body, ok := c.sceneOutletChange(id, target.id)
		_, duplicate := e.sceneDefaults[id]
		if !ok || duplicate || single.id != id {
			return catalogEdit{}, outletReview{}, false
		}
		change, ok := c.projectVPNChange(single)
		if !ok {
			return catalogEdit{}, outletReview{}, false
		}
		number := numbers[id]
		effect := review.record(number, change, c.line(change.after.lineID).usable())
		if change.after.mapping > 0 {
			review.overridden = append(review.overridden, number)
		}
		body += "\n本场景 · " + effect
		preview, _, _ := strings.Cut(c.formatVPNPreview(single, change), "\n\n")
		lines := strings.Split(body+"\n"+preview, "\n")
		for i, line := range lines {
			lines[i] = reviewLabel(line)
		}
		review.pages = append(review.pages, strings.Join(lines, "\n"))
		e.sceneDefaults[id] = single.previousLineID
	}
	return e, review, true
}
