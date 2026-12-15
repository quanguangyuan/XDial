package main

import (
	"errors"
	"fmt"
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

func removalConfirmation(title string, all []memberChoice, ids []string) string {
	titleLine := fmt.Sprintf("从“%s”移除 %d 项，保留 %d 项？原线路和子组将保留。\n", title, len(ids), len(all)-len(ids))
	return memberReviewList(titleLine, all, ids)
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
