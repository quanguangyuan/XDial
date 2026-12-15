package main

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

// Keep the projection limited to labels, references and editing constraints.
// In particular neither a rule URL nor a test URL belongs in menu state.
type routingCatalog struct {
	// Membership follows stored resource IDs. Display names can collide, and
	// a global group may refer to a source without belonging to its profile.
	lineSources, ruleSources map[string]string
	groups                   []groupRow
	rules                    []ruleRow
	mappings                 map[string]mappingRow
}
type groupRow struct {
	interval                        string
	customURL, invalidInterval      bool
	id, selected                    string
	members                         []string
	automatic, followed, referenced bool
}
type ruleRow struct {
	summary         string
	editable        bool
	refs            int
	id, name, label string
	enabled         bool
}
type mappingRow struct {
	source              string
	bindings            []bindingRow
	remote, interleaved bool
}
type bindingRow struct {
	rule, line string
	conditions int
}

func (c *catalog) projectRouting(src editSources, p *config.Profile) {
	c.automatic = src.RuntimeMetadata.Automatic
	c.lineUses = lineReferences(p, src.Profiles)
	c.lineSources, c.ruleSources = map[string]string{}, map[string]string{}
	sourceNames := map[string]string{}
	names := map[string]string{}
	local := map[string]bool{}
	refs := ruleReferences(p)
	for _, r := range src.Profiles {
		sourceNames[r.ID] = safeLabel(r.Name)
		for _, l := range r.Profile.Lines {
			c.lineSources[l.ID] = r.ID
		}
		for _, rule := range r.Profile.Rules {
			c.ruleSources[rule.ID] = r.ID
			names[rule.ID] = safeLabel(r.Name)
			local[rule.ID] = r.Source == nil
		}
	}
	for _, r := range p.RuleSets {
		label := safeLabel(r.Name) + " · " + names[r.ID]
		if r.Invert {
			label = "排除 · " + label
		}
		if !r.Enabled {
			label += " · 已停用"
		}
		c.rules = append(c.rules, ruleRow{summary: ruleSummary(r), id: r.ID, name: safeLabel(r.Name), label: label, enabled: r.Enabled, refs: refs[r.ID], editable: local[r.ID] && simpleManual(&r)})
	}
	for _, l := range p.Lines {
		if !l.IsGroup() {
			continue
		}
		chosen := l.GroupDefault
		if l.Type == config.LineTypeSelector && chosen == "" && len(l.GroupMembers) > 0 {
			chosen = l.GroupMembers[0]
		}
		interval := l.GroupInterval
		invalid := !validTestInterval(interval)
		if invalid {
			interval = ""
		}
		c.groups = append(c.groups, groupRow{interval: interval, invalidInterval: invalid, customURL: l.GroupURL != "", id: l.ID, selected: chosen, members: l.GroupMembers, automatic: l.Type == config.LineTypeURLTest, followed: src.followed(l.ID), referenced: editReferenced(p, src.Profiles, l.ID)})
	}
	c.mappings = map[string]mappingRow{}
	for _, sc := range p.Scenarios {
		row := mappingRow{source: sourceNames[src.ScenarioSources[sc.ID]], remote: src.remote(src.ScenarioSources[sc.ID]), interleaved: len(sc.MatchOrder) > 0}
		for _, b := range sc.Bindings {
			row.bindings = append(row.bindings, bindingRow{b.RuleSetID, b.LineID, len(b.ConditionIDs)})
		}
		c.mappings[sc.ID] = row
	}
}
func (s editSources) remote(id string) bool {
	return slices.ContainsFunc(s.Profiles, func(r editRecord) bool { return r.ID == id && r.Source != nil })
}
func (s editSources) followed(id string) bool {
	g := s.GroupSources[id]
	return g.FollowsMembers || s.remote(g.ProfileID)
}

// Groups and scenarios are global schema-3 resources. Patch just the owned
// fields, then let the shared core validate the entire dependency graph.
func checkedResources(root editObject) (string, error) {
	out := string(editJSON(root))
	if _, err := config.ProfileLibraryRuntime(out); err != nil {
		return "", errors.New("配置无效，请检查组嵌套、自动组中的直连或规则引用")
	}
	return out, nil
}
func selectable(line *config.Line) bool {
	return line != nil && line.Enabled && (!line.IsGroup() || len(line.GroupMembers) > 0)
}
func memberType(kind config.LineType) bool {
	return kind != config.LineTypeVPN && kind != config.LineTypeTailscale
}
func updateGroup(root editObject, p *config.Profile, src editSources, e catalogEdit) (string, error) {
	var groups []editObject
	if raw := root["groups"]; raw != nil && json.Unmarshal(raw, &groups) != nil {
		return "", editInvalid
	}
	if e.op == "groupFromLines" {
		order := make([]string, 0, len(p.Lines))
		for _, l := range p.Lines {
			if l.IsGroup() && strings.EqualFold(safeLabel(l.Name), safeLabel(e.name)) {
				return "", errGroupCopyName
			}
			order = append(order, l.ID)
		}
		if e.id != "" || !validGroupSelection(p, order, e.memberIDs) {
			return "", errChanged
		}
		groupID := editNewID("group-")
		next := editObject{"id": editJSON(groupID), "name": editJSON(e.name), "enabled": editJSON(true), "group_members": editJSON(e.memberIDs)}
		if e.automaticGroup {
			if e.lineID != "" {
				return "", editInvalid
			}
			next["type"] = editJSON(config.LineTypeURLTest)
		} else {
			if !slices.Contains(e.memberIDs, e.lineID) {
				return "", errChanged
			}
			next["type"] = editJSON(config.LineTypeSelector)
			next["group_default"] = editJSON(e.lineID)
		}
		groups = append(groups, next)
		root["groups"] = editJSON(groups)
		// Validate both changes in memory. Only the final library reaches Store.Save.
		nextLibrary, err := checkedResources(root)
		if err != nil || e.targetSceneID == "" {
			return nextLibrary, err
		}
		return editLibrary(nextLibrary, catalogEdit{op: "defaultOutlet", id: e.targetSceneID, previousLineID: e.previousLineID, lineID: groupID})
	}
	if e.op == "group" && e.id == "" {
		groups = append(groups, editObject{"id": editJSON(editNewID("group-")), "name": editJSON(e.name), "type": editJSON(config.LineTypeSelector), "enabled": editJSON(true), "group_members": editJSON([]string{})})
		root["groups"] = editJSON(groups)
		return checkedResources(root)
	}
	line := p.FindLine(e.id)
	i := slices.IndexFunc(groups, func(g editObject) bool { var id string; return json.Unmarshal(g["id"], &id) == nil && id == e.id })
	if line == nil || !line.IsGroup() || i < 0 {
		return "", errors.New("线路组不存在")
	}
	if src.followed(e.id) && e.op != "chooseMember" && e.op != "groupTiming" {
		return "", errors.New("订阅组仅允许选择出口或修改测速参数")
	}
	group := groups[i]
	members := line.GroupMembers
	j := slices.Index(members, e.lineID)
	candidate := p.FindLine(e.lineID)
	switch e.op {
	case "copyGroup", "copyGroupSelection":
		selected := line.GroupDefault
		if e.op == "copyGroupSelection" {
			if !validGroupSelection(p, members, e.memberIDs) {
				return "", errChanged
			}
			members = e.memberIDs
			if line.Type == config.LineTypeSelector && !slices.Contains(members, selected) {
				selected = members[0]
			}
		}
		for _, l := range p.Lines {
			if l.IsGroup() && strings.EqualFold(safeLabel(l.Name), safeLabel(e.name)) {
				return "", errGroupCopyName
			}
		}
		// Build a new local group from shared IDs. Never duplicate the private
		// test URL, subscription ownership or unknown fields from the source.
		next := editObject{"id": editJSON(editNewID("group-")), "name": editJSON(e.name), "enabled": editJSON(line.Enabled), "type": editJSON(line.Type), "group_members": editJSON(append([]string{}, members...))}
		if line.Type == config.LineTypeSelector && selected != "" {
			next["group_default"] = editJSON(selected)
		}
		if line.GroupInterval != "" && validTestInterval(line.GroupInterval) {
			next["group_interval"] = editJSON(line.GroupInterval)
		}
		groups = append(groups, next)
	case "groupTiming":
		if err := e.timing.patch(group); err != nil {
			return "", err
		}
	case "group":
		group["name"] = editJSON(e.name)
	case "removeGroup":
		if editReferenced(p, src.Profiles, e.id) {
			return "", errors.New("线路组仍被引用")
		}
		groups = slices.Delete(groups, i, i+1)
		if _, ok := src.GroupSources[e.id]; ok {
			var ownership editObject
			if json.Unmarshal(root["groupSources"], &ownership) != nil {
				return "", editInvalid
			}
			delete(ownership, e.id)
			root["groupSources"] = editJSON(ownership)
		}
	case "chooseMember":
		if e.lineID == "" {
			if len(members) == 0 {
				return "", errors.New("请先添加组成员")
			}
			group["type"] = editJSON(config.LineTypeURLTest)
			delete(group, "group_default")
		} else {
			if j < 0 || !selectable(candidate) {
				return "", errors.New("请选择启用的组成员")
			}
			group["type"] = editJSON(config.LineTypeSelector)
			group["group_default"] = editJSON(e.lineID)
		}
	case "addMember", "addMembers":
		ids := e.memberIDs
		if e.op == "addMember" {
			ids = []string{e.lineID}
		}
		if len(ids) == 0 {
			return "", errors.New("请至少选择一项")
		}
		lines := make(map[string]*config.Line, len(p.Lines))
		for i := range p.Lines {
			lines[p.Lines[i].ID] = &p.Lines[i]
		}
		for _, id := range members {
			delete(lines, id)
		}
		for _, id := range ids {
			l := lines[id]
			if id == "" || id == e.id || !selectable(l) || !memberType(l.Type) {
				return "", errors.New("包含重复或不可用成员，本次未添加")
			}
			delete(lines, id)
		}
		group["group_members"] = editJSON(append(slices.Clone(members), ids...))
	case "replaceMember":
		if err := patchGroupSlot(group, line, candidate, e); err != nil {
			return "", err
		}
	case "removeMember", "removeMembers":
		ids := e.memberIDs
		if e.op == "removeMember" {
			ids = []string{e.lineID}
		}
		if err := patchGroupRemoval(group, line, ids, editReferenced(p, src.Profiles, e.id)); err != nil {
			return "", err
		}
	case "moveMembers":
		next, ok := reorderMembers(members, e.memberIDs, e.toMember, e.toIndex)
		if !ok {
			return "", errChanged
		}
		if line.Type == config.LineTypeSelector && line.GroupDefault == "" && next[0] != members[0] {
			group["group_default"] = editJSON(members[0])
		}
		group["group_members"] = editJSON(next)
	case "memberUp", "memberDown", "moveMember":
		if j < 0 {
			return "", errors.New("成员不存在")
		}
		// An implicit first member is a selection too. Pin it before reordering.
		selected := line.GroupDefault
		if selected == "" && line.Type == config.LineTypeSelector {
			selected = members[0]
		}
		to := j + 1
		switch e.op {
		case "memberUp":
			to = j - 1
		case "moveMember":
			to = e.toIndex
			if j != e.index || to < 0 || to >= len(members) || members[to] != e.toMember {
				return "", errChanged
			}
		}
		if !moveTo(members, j, to) {
			return "", errors.New("无法移动此成员")
		}
		if selected != "" {
			group["group_default"] = editJSON(selected)
		}
		group["group_members"] = editJSON(members)
	default:
		return "", editInvalid
	}
	root["groups"] = editJSON(groups)
	return checkedResources(root)
}
func moveOne[T any](items []T, i int, up bool) bool {
	j := i + 1
	if up {
		j = i - 1
	}
	return moveTo(items, i, j)
}

// j is the final position, even when moving down past several entries.
func moveTo[T any](items []T, i, j int) bool {
	if i == j || i < 0 || i >= len(items) || j < 0 || j >= len(items) {
		return false
	}
	item := items[i]
	if i < j {
		copy(items[i:j], items[i+1:j+1])
	} else {
		copy(items[j+1:i+1], items[j:i])
	}
	items[j] = item
	return true
}
func updateMapping(root editObject, p *config.Profile, e catalogEdit) (string, error) {
	var scenes []editObject
	i := slices.IndexFunc(p.Scenarios, func(s config.Scenario) bool { return s.ID == e.id })
	if i < 0 || json.Unmarshal(root["scenarios"], &scenes) != nil || i >= len(scenes) {
		return "", editInvalid
	}
	sc := p.Scenarios[i]
	if e.op == "defaultOutlet" {
		// Patch only the fallback. In particular, never rewrite the displayed
		// (sanitized) scene name or reorder imported interleaved bindings.
		var id string
		if json.Unmarshal(scenes[i]["id"], &id) != nil || id != e.id || sc.DefaultLineID != e.previousLineID {
			return "", errChanged
		}
		if sc.DefaultSubscriptionID != "" {
			return "", errors.New("订阅默认出口仅可查看")
		}
		if e.lineID == sc.DefaultLineID || !selectable(p.FindLine(e.lineID)) {
			return "", errors.New("请选择其他已启用的线路或非空组")
		}
		scenes[i]["default_line_id"] = editJSON(e.lineID)
		root["scenarios"] = editJSON(scenes)
		return checkedResources(root)
	}
	if len(sc.MatchOrder) > 0 && e.op != "setBinding" && e.op != "setBindings" {
		return "", errors.New("交错匹配顺序仅允许更换出口")
	}
	var rows []editObject
	if raw := scenes[i]["bindings"]; raw != nil && json.Unmarshal(raw, &rows) != nil {
		return "", editInvalid
	}
	if len(rows) != len(sc.Bindings) {
		return "", editInvalid
	}
	adding := e.op == "addBinding" || e.op == "addBindings"
	targeted := e.op == "setBindings" || e.op == "removeBindings" || e.op == "moveBinding" || e.op == "reorderBindings"
	if !adding && !targeted && (e.index < 0 || e.index >= len(rows) || sc.Bindings[e.index].RuleSetID != e.ruleID) {
		return "", errors.New("规则映射已变化")
	}
	if adding || e.op == "setBinding" || e.op == "setBindings" {
		target := p.FindLine(e.lineID)
		if !selectable(target) {
			return "", errors.New("请选择已启用的线路或非空组")
		}
	}
	switch e.op {
	case "addBinding", "addBindings":
		ids := e.ruleIDs
		if e.op == "addBinding" {
			ids = []string{e.ruleID}
		}
		if len(ids) == 0 {
			return "", errors.New("请先选择规则")
		}
		wanted := make(map[string]bool, len(ids))
		for _, id := range ids {
			if id == "" || wanted[id] {
				return "", errors.New("规则重复或无效")
			}
			wanted[id] = true
		}
		for _, b := range sc.Bindings {
			if wanted[b.RuleSetID] {
				return "", errors.New("规则已绑定，请重新选择")
			}
		}
		// Append in F8 order regardless of click order. Keep all existing rows
		// ahead of the new bindings and validate the resulting library once.
		for _, r := range p.RuleSets {
			if wanted[r.ID] && r.Enabled {
				rows = append(rows, editObject{"rule_set_id": editJSON(r.ID), "line_id": editJSON(e.lineID)})
				delete(wanted, r.ID)
			}
		}
		if len(wanted) > 0 {
			return "", errors.New("包含停用或不存在的规则，本次未添加")
		}
	case "reorderBindings":
		next, ok := reorderedBindings(rows, sc.Bindings, e.bindingTargets)
		if !ok {
			return "", errChanged
		}
		rows = next
	case "setBindings", "removeBindings", "moveBinding":
		seen, err := checkedBindingTargets(sc.Bindings, e.bindingTargets)
		if err != nil {
			return "", err
		}
		if e.op == "moveBinding" {
			// Both endpoints are pinned to their original rule and outlet above.
			if len(e.bindingTargets) != 2 || !moveTo(rows, e.bindingTargets[0].index, e.bindingTargets[1].index) {
				return "", editInvalid
			}
		} else if e.op == "removeBindings" {
			rows = withoutBindings(rows, seen)
		} else {
			for j := range seen {
				rows[j]["line_id"] = editJSON(e.lineID)
			}
		}
	case "setBinding":
		rows[e.index]["line_id"] = editJSON(e.lineID)
	case "removeBinding":
		rows = slices.Delete(rows, e.index, e.index+1)
	case "bindingUp", "bindingDown":
		if !moveOne(rows, e.index, e.op == "bindingUp") {
			return "", errors.New("无法移动此映射")
		}
	default:
		return "", editInvalid
	}
	scenes[i]["bindings"] = editJSON(rows)
	root["scenarios"] = editJSON(scenes)
	return checkedResources(root)
}

// Keep a stable list across filters. Search only the displayed label, never
// an endpoint or raw subscription data. A selection follows the resource ID.
type memberChoice struct {
	id, label string
	ordinal   int
}

func matchesMember(label string, words []string) bool {
	label = strings.ToLower(label)
	return !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(label, word) })
}
func filterMembers(all []memberChoice, query string, selection map[string]bool, selectedOnly bool) []memberChoice {
	return matchingRows(all, strings.Fields(strings.ToLower(query)), nil, selection, selectedOnly)
}

// Numbered pickers retain full-list ordinals even after removing unavailable
// rows. An invalid position list must never widen a batch selection.
func filterNumberedRows(all []memberChoice, query string, selection map[string]bool, selectedOnly bool) []memberChoice {
	wanted, words := numberedQuery(strings.Fields(strings.ToLower(query)))
	return matchingRows(all, words, wanted, selection, selectedOnly)
}

// A nil set means text-only search. An empty set rejects malformed numbers.
func numberedQuery(words []string) (map[int]bool, []string) {
	if len(words) == 0 {
		return nil, nil
	}
	var numbers string
	switch {
	case strings.HasPrefix(words[0], "#"), strings.HasPrefix(words[0], "＃"):
		numbers = strings.TrimPrefix(strings.Replace(words[0], "＃", "#", 1), "#")
		words = words[1:]
	case len(words) >= 3 && words[0] == "第" && (words[2] == "条" || words[2] == "项"):
		numbers, words = words[1], words[3:]
	case strings.HasPrefix(words[0], "第") && (strings.HasSuffix(words[0], "条") || strings.HasSuffix(words[0], "项")):
		suffix := "条"
		if strings.HasSuffix(words[0], "项") {
			suffix = "项"
		}
		numbers, words = strings.TrimSuffix(strings.TrimPrefix(words[0], "第"), suffix), words[1:]
	default:
		return nil, words
	}
	wanted := make(map[int]bool)
	for _, number := range strings.Split(strings.ReplaceAll(numbers, "，", ","), ",") {
		pos, err := strconv.Atoi(number)
		if err != nil || pos < 1 || strings.HasPrefix(number, "+") {
			return map[int]bool{}, nil
		}
		wanted[pos] = true
	}
	return wanted, words
}

func matchingRows(all []memberChoice, words []string, wanted map[int]bool, selection map[string]bool, selectedOnly bool) []memberChoice {
	var result []memberChoice
	for _, v := range all {
		if wanted != nil && !wanted[v.ordinal] || selectedOnly && !selection[v.id] {
			continue
		}
		if matchesMember(v.label, words) {
			result = append(result, v)
		}
	}
	return result
}

func chosenMembers(all []memberChoice, selection map[string]bool) []string {
	var ids []string
	for _, v := range all {
		if selection[v.id] {
			ids = append(ids, v.id)
		}
	}
	return ids
}

// Both preview and save use original row numbers, including repeated rules.
func checkedBindingTargets(rows []config.RuleBinding, targets []bindingTarget) (map[int]bool, error) {
	if len(targets) == 0 {
		return nil, errors.New("请先选择映射")
	}
	seen := make(map[int]bool, len(targets))
	for _, t := range targets {
		j := t.index
		if j < 0 || j >= len(rows) || seen[j] || rows[j].RuleSetID != t.rule || rows[j].LineID != t.line {
			return nil, errChanged
		}
		seen[j] = true
	}
	return seen, nil
}

func withoutBindings[T any](rows []T, removed map[int]bool) []T {
	kept := make([]T, 0, len(rows)-len(removed))
	for j, row := range rows {
		if !removed[j] {
			kept = append(kept, row)
		}
	}
	return kept
}

// Preview and save use the same full permutation. Move the original objects
// to retain condition subsets and fields unknown to the UI.
func reorderedBindings[T any](rows []T, bindings []config.RuleBinding, order []bindingTarget) ([]T, bool) {
	if len(rows) != len(bindings) || len(order) != len(rows) {
		return nil, false
	}
	if _, err := checkedBindingTargets(bindings, order); err != nil {
		return nil, false
	}
	next := make([]T, len(rows))
	changed := false
	for i, t := range order {
		next[i] = rows[t.index]
		changed = changed || i != t.index
	}
	return next, changed
}

func patchGroupSlot(group editObject, line, candidate *config.Line, e catalogEdit) error {
	members := line.GroupMembers
	j := slices.Index(members, e.lineID)
	if e.index < 0 || e.index >= len(members) || members[e.index] != e.previousLineID {
		return errChanged
	}
	if e.lineID == "" || e.lineID == line.ID || j >= 0 || !selectable(candidate) || !memberType(candidate.Type) {
		return errors.New("请选择尚未加入本组的可用成员")
	}
	// Keep an implicit first choice implicit. An explicit choice follows
	// the replaced slot in the same validated library transaction.
	if line.Type == config.LineTypeSelector && line.GroupDefault == e.previousLineID {
		group["group_default"] = editJSON(e.lineID)
	}
	next := slices.Clone(members)
	next[e.index] = e.lineID
	group["group_members"] = editJSON(next)
	return nil
}

func patchGroupRemoval(group editObject, line *config.Line, ids []string, referenced bool) error {
	kept, err := remainingMembers(line, ids, referenced)
	if err != nil {
		return err
	}
	if len(kept) == 0 {
		delete(group, "group_default")
		group["type"] = editJSON(config.LineTypeSelector)
	}
	group["group_members"] = editJSON(kept)
	return nil
}
