package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

// Validate the entire set before writing the group. An unknown or ambiguous
// ID must never turn a request into a partial removal.
func remainingMembers(line *config.Line, ids []string, referenced bool) ([]string, error) {
	members := line.GroupMembers
	if len(ids) == 0 || len(ids) > len(members) {
		return nil, errors.New("请选择现有成员")
	}
	remove := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id == "" || remove[id] {
			return nil, errors.New("成员重复或无效")
		}
		remove[id] = true
	}
	selected := line.GroupDefault
	if selected == "" && line.Type == config.LineTypeSelector {
		selected = members[0]
	}
	if len(members) > 1 && remove[selected] {
		return nil, errors.New("请先选择其他固定出口")
	}
	kept := make([]string, 0, len(members)-len(ids))
	for _, id := range members {
		if found, ok := remove[id]; ok {
			if !found {
				return nil, errors.New("组内存在重复成员，请先检查配置")
			}
			remove[id] = false
		} else {
			kept = append(kept, id)
		}
	}
	if len(kept) != len(members)-len(ids) {
		return nil, errors.New("成员不存在，本次未移除")
	}
	if len(kept) == 0 && referenced {
		return nil, errors.New("使用中的组不能移除最后一项")
	}
	return kept, nil
}

// The same single-member restrictions apply from F3 and F5. The library
// validates the entire edit again before committing it.
func (g groupRow) removalBlock(id string) string {
	switch {
	case g.followed:
		return "订阅成员只读"
	case len(g.members) == 1 && g.referenced:
		return "使用中的组至少保留一项"
	case len(g.members) > 1 && !g.automatic && g.selected == id:
		return "请先选择其他固定出口"
	}
	return ""
}

func (c catalog) removalDestinations(id string) ([]memberChoice, map[string]string) {
	rows := c.directMemberships(id)
	blocked := map[string]string{}
	for i, r := range rows {
		g := c.groups[r.ordinal-1]
		rows[i].label += fmt.Sprintf(" · 第 %d 个成员", slices.Index(g.members, id)+1)
		blocked[g.id] = g.removalBlock(id)
	}
	return rows, blocked
}

func (c catalog) lineRemovalDraft(target, group memberChoice) (catalogEdit, string, bool) {
	if target.ordinal < 1 || target.ordinal > len(c.lines) || group.ordinal < 1 || group.ordinal > len(c.groups) {
		return catalogEdit{}, "", false
	}
	l, g := c.lines[target.ordinal-1], c.groups[group.ordinal-1]
	index := slices.Index(g.members, l.id)
	if l.id == "" || l.id != target.id || !memberType(l.kind) || g.id != group.id || index < 0 || g.removalBlock(l.id) != "" {
		return catalogEdit{}, "", false
	}
	body := fmt.Sprintf("F3 第 %d 条 · %s\n从 F5 第 %d 组 · %s 移除第 %d 个成员，保留 %d 项。\n原线路或子组仍保留，其他组成员不变。\n\n%s\n确认移除？", target.ordinal, l.label(), group.ordinal, groupTitle(c.line(g.id)), index+1, len(g.members)-1, c.memberChangeImpact(g, []string{l.id}, false))
	return catalogEdit{op: "removeMember", id: g.id, lineID: l.id}, body, true
}

func removalChoices(g groupRow, all []memberChoice) memberOptions {
	options := memberOptions{removal: true}
	if g.followed {
		return options
	}
	for _, row := range all {
		if !g.automatic && g.selected == row.id && len(all) > 1 {
			row.label += " · 请先选择其他固定出口"
			options.blocked = append(options.blocked, row)
		} else {
			options.available = append(options.available, row)
		}
	}
	options.keepOne = g.referenced && len(options.blocked) == 0
	return options
}

func (c catalog) removalConfirmation(g groupRow, all []memberChoice, ids []string) string {
	title := fmt.Sprintf("从“%s”移除 %d 项，保留 %d 项。原线路和子组将保留。\n", groupTitle(c.line(g.id)), len(ids), len(all)-len(ids))
	return memberReviewList(title, all, ids) + "\n\n" + c.memberChangeImpact(g, ids, false) + "\n确认移除？"
}

// Distinguish a change to the group's current choice from a change to its
// alternatives. Scene links alone do not imply that traffic will move.
func (c catalog) memberChangeImpact(g groupRow, ids []string, replacing bool) string {
	var note string
	switch {
	case !replacing && len(ids) == len(g.members):
		note = "移除后成为空组，不再选择出口。"
	case g.automatic:
		note = "自动候选成员将变化，保留自动选择，不启动测速。"
	case replacing && len(ids) == 1 && ids[0] == g.selected:
		note = "固定出口将同步改为新成员。"
	default:
		note = "仅变更备用成员，固定出口不变 · " + c.line(g.selected).label()
	}
	return fmt.Sprintf("%s\n本组有 %d 处直接引用。\n%s", note, len(c.lineUses[g.id]), c.groupSceneImpact(g.id))
}

func memberReviewList(title string, all []memberChoice, ids []string) string {
	selected := map[string]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	var body strings.Builder
	body.WriteString(title)
	shown := 0
	for _, row := range all {
		if !selected[row.id] {
			continue
		}
		if shown == 8 {
			fmt.Fprintf(&body, "\n另有 %d 项，选择“否”返回已选列表核对。", len(ids)-shown)
			break
		}
		fmt.Fprintf(&body, "\n%d. %s", row.ordinal, row.label)
		shown++
	}
	return body.String()
}

// Match an explicit member position as a phrase. A group size or a digit
// elsewhere in its label must not satisfy the position filter.
func filterMemberships(all []memberChoice, query string) []memberChoice {
	fields := strings.Fields(query)
	if len(fields) == 3 && fields[0] == "第" && fields[2] == "个成员" {
		if n, err := strconv.Atoi(fields[1]); err == nil {
			suffix := fmt.Sprintf(" · 第 %d 个成员", n)
			var rows []memberChoice
			for _, r := range all {
				if strings.HasSuffix(r.label, suffix) {
					rows = append(rows, r)
				}
			}
			return rows
		}
	}
	return filterMembers(all, query, nil, false)
}
