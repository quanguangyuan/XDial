package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kafeifei/xdial/core/config"
)

// F8 pins one rule across outlets. F3 pins one old outlet across rules.
func (e catalogEdit) matchesOutlet(rule, line string) bool {
	if rule == "" || line == e.lineID {
		return false
	}
	switch e.op {
	case "ruleOutlets":
		return rule == e.ruleID
	case "lineOutlets":
		return line != "" && line == e.previousLineID
	}
	return false
}

// Each selection pins the scene, binding position, old outlet and rule.
// Patch only line_id and validate the complete library before one save.
func updateRuleOutlets(root editObject, p *config.Profile, src editSources, e catalogEdit) (string, error) {
	var scenes []editObject
	if len(e.sceneBindings) == 0 || !selectable(p.FindLine(e.lineID)) || json.Unmarshal(root["scenarios"], &scenes) != nil || len(scenes) != len(p.Scenarios) {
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
			if !e.matchesOutlet(t.rule, t.line) || rows[t.index] == nil {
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

// Index saved reference numbers, including gaps for defaults and groups.
// A search or the read-only partition never changes the winning binding.
type outletReference struct{ scene, mapping, role string }

func (ref outletReference) matches(key, value string) bool {
	switch key {
	case "场景":
		return ref.scene == value
	case "映射":
		return ref.mapping == value
	case "单目标":
		return ref.role == value
	}
	return false
}

func (c catalog) ruleOutletOptions(uses []lineUse, target memberChoice) memberOptions {
	opts := memberOptions{replacement: fmt.Sprintf("F3 #%d · %s", target.ordinal, target.label)}
	origins := c.sceneVPNOrigins()
	scenes := make(map[string]string, len(c.scenes))
	for i, sc := range c.scenes {
		scenes[sc.id] = "#" + strconv.Itoa(i+1)
	}
	refs := make(map[int]outletReference, len(uses))
	opts.rowFilter = func(rows []memberChoice, query string, chosen map[string]bool, only bool) []memberChoice {
		if only {
			rows = matchingRows(rows, nil, nil, chosen, true)
		}
		return filterCatalogRows(rows, query, []string{"场景", "映射", "单目标"}, func(row memberChoice, key, value string) bool {
			ref, ok := refs[row.ordinal]
			return ok && value != "" && ref.matches(key, value)
		})
	}
	for i, row := range c.referenceChoices(uses) {
		u := uses[i]
		// Keep F3 reference numbers even when defaults or groups occupy earlier rows.
		if u.kind != "mapping" {
			continue
		}
		row.id = strconv.Itoa(row.ordinal)
		m := c.mappings[u.owner]
		if u.index < 0 || u.index >= len(m.bindings) {
			continue
		}
		line := m.bindings[u.index].line
		v := origins[u.owner]
		refs[row.ordinal] = outletReference{scenes[u.owner], "#" + strconv.Itoa(u.index+1), v.mappingRole(line, u)}
		u.label = row.label
		row.label = v.referenceLabel(line, u)
		if m.remote {
			opts.blocked = append(opts.blocked, row)
			continue
		}
		if line == target.id {
			row.label += " · 出口相同"
			opts.blocked = append(opts.blocked, row)
			continue
		}
		opts.available = append(opts.available, row)
	}
	return opts
}

// Count a scene once even when the selected bindings span multiple pages.
type outletReview struct {
	pages                   []string
	lost, switched, added   []int
	originOnly, unchanged   []int
	unavailable, overridden []int
}

func (r *outletReview) record(number int, change vpnChange, usable bool) string {
	before, after := change.before, change.after
	if after.lineID != "" && !usable {
		r.unavailable = append(r.unavailable, number)
	}
	switch {
	case before.lineID != "" && after.lineID == "":
		r.lost = append(r.lost, number)
		return "失去 VPN"
	case before.lineID == "" && after.lineID != "":
		r.added = append(r.added, number)
		return "新增 VPN"
	case before.lineID != after.lineID:
		r.switched = append(r.switched, number)
		return "更换 VPN"
	case before != after:
		r.originOnly = append(r.originOnly, number)
		return "仅来源变化"
	default:
		r.unchanged = append(r.unchanged, number)
		return "选择不变"
	}
}

func (r outletReview) summary() string {
	var s strings.Builder
	s.WriteString("单目标 VPN 影响（按 F2 场景编号）")
	write := func(label string, numbers []int) {
		if len(numbers) == 0 {
			return
		}
		fmt.Fprintf(&s, "\n%s %d 个 ·", label, len(numbers))
		for _, n := range numbers[:min(6, len(numbers))] {
			fmt.Fprintf(&s, " #%d", n)
		}
		if len(numbers) > 6 {
			s.WriteString(" …")
		}
	}
	write("失去 VPN", r.lost)
	write("更换 VPN", r.switched)
	write("新增 VPN", r.added)
	write("仅来源变化", r.originOnly)
	write("选择不变", r.unchanged)
	write("其中 F6 映射优先", r.overridden)
	write("其中保存后不可拨", r.unavailable)
	return s.String()
}

func (c catalog) ruleOutletDraft(rule ruleRow, uses []lineUse, target memberChoice, ids []string) (catalogEdit, outletReview, bool) {
	return c.outletDraft(catalogEdit{op: "ruleOutlets", ruleID: rule.id}, "规则 · "+reviewLabel(rule.label), uses, target, ids)
}

func (c catalog) lineOutletDraft(source, target memberChoice, ids []string) (catalogEdit, outletReview, bool) {
	if source.ordinal < 1 || source.ordinal > len(c.lines) || c.lines[source.ordinal-1].id != source.id {
		return catalogEdit{}, outletReview{}, false
	}
	title := fmt.Sprintf("原出口 F3 #%d · %s", source.ordinal, reviewLabel(c.lines[source.ordinal-1].label()))
	return c.outletDraft(catalogEdit{op: "lineOutlets", previousLineID: source.id}, title, c.lineUses[source.id], target, ids)
}

func (c catalog) outletDraft(e catalogEdit, title string, uses []lineUse, target memberChoice, ids []string) (catalogEdit, outletReview, bool) {
	e.lineID = target.id
	e.sceneBindings = map[string][]bindingTarget{}
	if len(ids) == 0 || target.ordinal < 1 || target.ordinal > len(c.lines) || c.lines[target.ordinal-1].id != target.id || !c.lines[target.ordinal-1].canStartScene() {
		return catalogEdit{}, outletReview{}, false
	}
	numbers := map[string][]int{}
	seen := map[int]bool{}
	for _, id := range ids {
		n, err := strconv.Atoi(id)
		if err != nil || n < 1 || n > len(uses) || seen[n] {
			return catalogEdit{}, outletReview{}, false
		}
		seen[n] = true
		u := uses[n-1]
		m := c.mappings[u.owner]
		if u.kind != "mapping" || m.remote || u.index < 0 || u.index >= len(m.bindings) {
			return catalogEdit{}, outletReview{}, false
		}
		b := m.bindings[u.index]
		if !e.matchesOutlet(b.rule, b.line) {
			return catalogEdit{}, outletReview{}, false
		}
		e.sceneBindings[u.owner] = append(e.sceneBindings[u.owner], bindingTarget{u.index, b.rule, b.line})
		numbers[u.owner] = append(numbers[u.owner], n)
	}
	// Keep each page tied to one scene. Compute the VPN effect from all
	// selected bindings for that scene, including those on other pages.
	ruleLabels := map[string]string{}
	if e.op == "lineOutlets" {
		for i, r := range c.rules {
			ruleLabels[r.id] = fmt.Sprintf("规则 F8 #%d · %s", i+1, reviewLabel(r.label))
		}
	}
	var review outletReview
	reviewed := 0
	for i, sc := range c.scenes {
		targets := e.sceneBindings[sc.id]
		if len(targets) == 0 {
			continue
		}
		edit := catalogEdit{op: "setBindings", id: sc.id, lineID: target.id, bindingTargets: targets}
		change, ok := c.projectVPNChange(edit)
		if !ok {
			return catalogEdit{}, outletReview{}, false
		}
		reviewed++
		effect := review.record(i+1, change, c.line(change.after.lineID).usable())
		preview, _, _ := strings.Cut(c.formatVPNPreview(edit, change), "\n\n")
		refs := numbers[sc.id]
		for start := 0; start < len(refs); start += 6 {
			end := min(start+6, len(refs))
			var page strings.Builder
			fmt.Fprintf(&page, "%s\n新出口 F3 #%d · %s\n场景 %d · %s · 第 %d–%d 条，共 %d 条", title, target.ordinal, reviewLabel(target.label), i+1, reviewLabel(sc.name), start+1, end, len(refs))
			for _, n := range refs[start:end] {
				u := uses[n-1]
				b := c.mappings[sc.id].bindings[u.index]
				detail := "原出口 " + reviewLabel(c.line(b.line).label())
				if e.op == "lineOutlets" {
					detail = ruleLabels[b.rule]
					if detail == "" {
						return catalogEdit{}, outletReview{}, false
					}
				}
				fmt.Fprintf(&page, "\n引用 #%d · 映射 %d · %s", n, u.index+1, detail)
				if b.conditions > 0 {
					fmt.Fprintf(&page, " · %d 个条件", b.conditions)
				}
			}
			fmt.Fprintf(&page, "\n本场景 · %s", effect)
			for _, line := range strings.Split(preview, "\n") {
				fmt.Fprintf(&page, "\n%s", reviewLabel(line))
			}
			review.pages = append(review.pages, page.String())
		}
	}
	return e, review, len(review.pages) > 0 && reviewed == len(e.sceneBindings)
}

func reviewLabel(s string) string {
	for n, i := 0, 0; i < len(s); n++ {
		if n == 42 {
			return s[:i] + "…"
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return s
}
