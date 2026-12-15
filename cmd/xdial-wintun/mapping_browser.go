package main

import (
	"fmt"
	"strings"
)

// Rule IDs may repeat in separate condition rows. Match the original row,
// rule and previous outlet against the same library revision before writing.
type bindingTarget struct {
	index      int
	rule, line string
}

// Repeated rule IDs can occur in imported conditions. Keep the original
// position on each row, including when only one of those rows is visible.
func (c catalog) mappingChoices(scene string, labels map[string]string) []memberChoice {
	ruleNumbers, lineNumbers := c.mappingNumbers()
	lines := make(map[string]string, len(c.lines))
	for _, l := range c.lines {
		lines[l.id] = "F3 " + lineNumbers[l.id] + " · " + l.label()
	}
	bindings := c.mappings[scene].bindings
	rows := make([]memberChoice, 0, len(bindings))
	for i, b := range bindings {
		desc := labels[b.rule]
		if number := ruleNumbers[b.rule]; number != "" {
			desc += " · F8 " + number
		}
		outlet := lines[b.line]
		if outlet == "" {
			outlet = "出口未找到"
		}
		if b.conditions > 0 {
			desc += fmt.Sprintf(" · %d 个条件", b.conditions)
		}
		rows = append(rows, memberChoice{b.rule, desc + " → " + outlet, i + 1})
	}
	return rows
}

// References belong to the mapped resource itself, not the final leaf of
// the saved path. In particular an automatic group has no offline winner.
func (c catalog) outletDetails(sc sceneRow, index int) ([]string, []lineUse) {
	bindings := c.mappings[sc.id].bindings
	if index < 0 || index >= len(bindings) {
		return nil, nil
	}
	return c.savedOutletDetails(fmt.Sprintf("%s · 映射 %d", c.sceneLabel(sc), index+1), bindings[index].line)
}

func (c catalog) savedOutletDetails(title, id string) ([]string, []lineUse) {
	uses := c.lineUses[id]
	exit := c.latencyExit(id)
	headers := []string{title + " · 出口 " + c.line(id).label(), "按保存的选择预览 · 未测速，未核实运行中的出口"}
	for _, label := range exit.path {
		headers = append(headers, "线路组 → "+label)
	}
	if exit.reason != "" {
		headers = append(headers, exit.reason)
	} else {
		for _, label := range exit.scope.rows {
			headers = append(headers, "目标 → "+label)
		}
	}
	headers = append(headers, fmt.Sprintf("出口共有 %d 处直接引用", len(uses)))
	return headers, uses
}

func (c catalog) mappingBatchDraft(sceneID string, target memberChoice, ids []string) (catalogEdit, string, bool) {
	sc := c.scene(sceneID)
	m, exists := c.mappings[sceneID]
	if !exists || sc.id == "" || m.remote || m.interleaved || len(ids) == 0 || target.ordinal < 1 || target.ordinal > len(c.lines) {
		return catalogEdit{}, "", false
	}
	l := c.lines[target.ordinal-1]
	if l.id != target.id || !l.canStartScene() {
		return catalogEdit{}, "", false
	}
	scene := c.sceneLabel(sc)
	chosen := map[string]bool{}
	for _, id := range ids {
		chosen[id] = true
	}
	ordered := make([]string, 0, len(ids))
	for _, v := range c.ruleChoices(sc.id) {
		if chosen[v.rule.id] && v.available() {
			ordered = append(ordered, v.rule.id)
		}
	}
	if len(ordered) != len(ids) {
		return catalogEdit{}, "", false
	}
	var body strings.Builder
	fmt.Fprintf(&body, "场景“%s”将追加 %d 条映射，统一使用 F3 #%d · %s。\n", scene, len(ids), target.ordinal, l.label())
	n := 0
	for i, r := range c.rules {
		if !chosen[r.id] {
			continue
		}
		if n == 8 {
			fmt.Fprintf(&body, "\n另有 %d 条", len(ids)-n)
			break
		}
		n++
		fmt.Fprintf(&body, "\n映射 %d · 规则 %d · %s", len(c.mappings[sc.id].bindings)+n, i+1, r.label)
	}
	body.WriteString("\n\n已有映射优先，默认出口不变。")
	return catalogEdit{op: "addBindings", id: sc.id, ruleIDs: ordered, lineID: l.id}, body.String(), true
}

// Keep the saved ordinals, including repeated rules and hidden unchanged rows.
func (c catalog) differentMappings(sceneID, outlet string, all []memberChoice) []memberChoice {
	m := c.mappings[sceneID]
	var rows []memberChoice
	if m.remote || len(all) != len(m.bindings) {
		return nil
	}
	for j, b := range m.bindings {
		if b.line != outlet {
			rows = append(rows, all[j])
		}
	}
	return rows
}

func (c catalog) replacementDraft(sceneID string, all []memberChoice, target memberChoice, targets []bindingTarget) (catalogEdit, string, bool) {
	sc := c.scene(sceneID)
	m := c.mappings[sceneID]
	if sc.id == "" || m.remote || len(all) != len(m.bindings) || target.ordinal < 1 || target.ordinal > len(c.lines) {
		return catalogEdit{}, "", false
	}
	l := c.lines[target.ordinal-1]
	if l.id != target.id || !l.canStartScene() {
		return catalogEdit{}, "", false
	}
	scene := c.sceneLabel(sc)
	var changes []bindingTarget
	var lines strings.Builder
	for _, b := range targets {
		if b.index < 0 || b.index >= len(m.bindings) || m.bindings[b.index].rule != b.rule || m.bindings[b.index].line != b.line {
			return catalogEdit{}, "", false
		}
		if b.line == target.id {
			continue
		}
		changes = append(changes, b)
		if len(changes) <= 8 {
			fmt.Fprintf(&lines, "\n%d. %s", b.index+1, all[b.index].label)
		}
	}
	if len(changes) == 0 {
		return catalogEdit{}, "", false
	}
	if len(changes) > 8 {
		fmt.Fprintf(&lines, "\n另有 %d 条", len(changes)-8)
	}
	body := fmt.Sprintf("场景“%s”中 %d 条映射将改用 F3 #%d · %s，跳过 %d 条相同出口。\n%s", scene, len(changes), target.ordinal, l.label(), len(targets)-len(changes), lines.String())
	return catalogEdit{op: "setBindings", id: sceneID, lineID: target.id, bindingTargets: changes}, body, true
}

// Both selected and unselected rows retain their own relative order. An
// unselected row changes position exactly when a selected row crosses it.
// Use full positions, never rule IDs (a rule may have several condition sets).
func mappingCrossings(all []memberChoice, order []bindingTarget, selected map[int]bool) string {
	var earlier, later int
	var details strings.Builder
	for pos, target := range order {
		old := target.index
		if old == pos || selected[old] {
			continue
		}
		count := &later
		if pos < old {
			count = &earlier
		}
		*count++
		// Show examples from both directions even in a large mixed move.
		if *count <= 3 {
			fmt.Fprintf(&details, "\n原第 %d 条 → 第 %d 条 · %s", old+1, pos+1, all[old].label)
		}
	}
	if omitted := max(0, earlier-3) + max(0, later-3); omitted > 0 {
		fmt.Fprintf(&details, "\n另有 %d 条未列出。", omitted)
	}
	return fmt.Sprintf("跨过 %d 条映射（提前 %d 条，后移 %d 条）%s\n条件重叠时，排在前面的规则优先匹配。", earlier+later, earlier, later, details.String())
}

func mappingMoveReview(all []memberChoice, from, to int) string {
	order := make([]bindingTarget, len(all))
	for i := range order {
		order[i].index = i
	}
	if !moveTo(order, from, to) {
		return ""
	}
	return mappingCrossings(all, order, map[int]bool{from: true})
}

// Reuse the same position and old-outlet checks as batch replacement, even
// for one row. Repeated rules may have distinct condition subsets.
func (c catalog) singleOutletDraft(original catalogEdit, all []memberChoice, target memberChoice) (catalogEdit, string, bool) {
	if original.lineID == target.id {
		return catalogEdit{}, "", false
	}
	switch original.op {
	case "defaultOutlet":
		if c.scene(original.id).defaultID == original.lineID {
			return c.sceneOutletChange(original.id, target.id)
		}
	case "setBinding":
		row := bindingTarget{original.index, original.ruleID, original.lineID}
		return c.replacementDraft(original.id, all, target, []bindingTarget{row})
	case "addBinding":
		return c.mappingBatchDraft(original.id, target, []string{original.ruleID})
	}
	return catalogEdit{}, "", false
}
