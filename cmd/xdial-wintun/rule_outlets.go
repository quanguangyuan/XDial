package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

// Each selection pins the scene, binding position, old outlet and rule.
// Patch only line_id and validate the complete library before one save.
func updateRuleOutlets(root editObject, p *config.Profile, src editSources, e catalogEdit) (string, error) {
	var scenes []editObject
	if len(e.sceneBindings) == 0 || e.ruleID == "" || !selectable(p.FindLine(e.lineID)) || json.Unmarshal(root["scenarios"], &scenes) != nil || len(scenes) != len(p.Scenarios) {
		return "", errChanged
	}
	changed := 0
	for i, sc := range p.Scenarios {
		targets, ok := e.sceneBindings[sc.ID]
		if !ok {
			continue
		}
		var rows []editObject
		var id string
		if src.remote(src.ScenarioSources[sc.ID]) || json.Unmarshal(scenes[i]["id"], &id) != nil || id != sc.ID || json.Unmarshal(scenes[i]["bindings"], &rows) != nil || len(rows) != len(sc.Bindings) {
			return "", errChanged
		}
		if _, err := checkedBindingTargets(sc.Bindings, targets); err != nil {
			return "", err
		}
		for _, t := range targets {
			if t.rule != e.ruleID || t.line == e.lineID || rows[t.index] == nil {
				return "", errChanged
			}
			rows[t.index]["line_id"] = editJSON(e.lineID)
		}
		scenes[i]["bindings"] = editJSON(rows)
		changed++
	}
	if changed != len(e.sceneBindings) {
		return "", errChanged
	}
	root["scenarios"] = editJSON(scenes)
	return checkedResources(root)
}

func (c catalog) ruleOutletOptions(uses []lineUse, target memberChoice) memberOptions {
	opts := memberOptions{replacement: fmt.Sprintf("F3 #%d · %s", target.ordinal, target.label)}
	for i, row := range c.referenceChoices(uses) {
		u := uses[i]
		row.id = strconv.Itoa(row.ordinal)
		m := c.mappings[u.owner]
		if m.remote {
			opts.blocked = append(opts.blocked, row)
			continue
		}
		if m.bindings[u.index].line == target.id {
			row.label += " · 出口相同"
			opts.blocked = append(opts.blocked, row)
			continue
		}
		opts.available = append(opts.available, row)
	}
	return opts
}

func (c catalog) ruleOutletDraft(rule ruleRow, uses []lineUse, target memberChoice, ids []string) (catalogEdit, string, bool) {
	e := catalogEdit{op: "ruleOutlets", ruleID: rule.id, lineID: target.id, sceneBindings: map[string][]bindingTarget{}}
	if len(ids) == 0 || target.ordinal < 1 || target.ordinal > len(c.lines) || c.lines[target.ordinal-1].id != target.id || !c.lines[target.ordinal-1].canStartScene() {
		return catalogEdit{}, "", false
	}
	var body strings.Builder
	fmt.Fprintf(&body, "%s · %d 条映射改用 F3 #%d · %s\n保留条件、顺序和默认出口。", rule.label, len(ids), target.ordinal, target.label)
	seen := map[int]bool{}
	for _, id := range ids {
		n, err := strconv.Atoi(id)
		if err != nil || n < 1 || n > len(uses) || seen[n] {
			return catalogEdit{}, "", false
		}
		seen[n] = true
		u := uses[n-1]
		m := c.mappings[u.owner]
		if m.remote || u.index < 0 || u.index >= len(m.bindings) {
			return catalogEdit{}, "", false
		}
		b := m.bindings[u.index]
		if b.rule != rule.id || b.line == target.id {
			return catalogEdit{}, "", false
		}
		e.sceneBindings[u.owner] = append(e.sceneBindings[u.owner], bindingTarget{u.index, b.rule, b.line})
		fmt.Fprintf(&body, "\n#%d · %s", n, u.label)
	}
	for i, sc := range c.scenes {
		if targets := e.sceneBindings[sc.id]; len(targets) > 0 {
			preview, ok := c.vpnPreview(catalogEdit{op: "setBindings", id: sc.id, lineID: target.id, bindingTargets: targets})
			if !ok {
				return catalogEdit{}, "", false
			}
			fmt.Fprintf(&body, "\n\n场景 %d · %s\n%s", i+1, sc.name, preview)
		}
	}
	return e, body.String(), true
}
