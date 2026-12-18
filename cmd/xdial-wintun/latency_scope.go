package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

// Only retain whether the shared core can construct a standalone outbound.
// No outbound settings or probe URLs are kept in the menu snapshot.
func standaloneCandidate(l *config.Line) bool {
	switch l.Type {
	case config.LineTypeDirect:
		return true
	case config.LineTypeTrojan, config.LineTypeShadowsocks, config.LineTypeVMess, config.LineTypeAnyTLS:
		return config.LineOutbound(l) != nil
	}
	return false
}

type latencyScope struct {
	candidates, connection, unavailable int
	rows, targets                       []string
}

// Supply only the group graph to the shared expander. A temporary root
// represents exactly the requested rows. Group outbounds retain references
// to Direct and incomplete leaves even when those have no proxy outbound.
func (c catalog) latencyScope(rows []memberChoice) latencyScope {
	var result latencyScope
	if len(rows) == 0 {
		return result
	}
	byID := make(map[string]lineRow, len(c.lines))
	for _, l := range c.lines {
		byID[l.id] = l
	}
	root := "preview"
	for byID[root].id != "" {
		root += "_"
	}
	members := make([]string, 0, len(rows))
	for _, r := range rows {
		members = append(members, r.id)
	}
	graph := config.Profile{Lines: []config.Line{{ID: root, Type: config.LineTypeSelector, Enabled: true, GroupMembers: members}}}
	expanded := map[string]bool{}
	for _, g := range c.groups {
		if l := byID[g.id]; l.enabled && len(g.members) > 0 {
			graph.Lines = append(graph.Lines, config.Line{ID: g.id, Type: config.LineTypeSelector, Enabled: true, GroupMembers: g.members})
			expanded[g.id] = true
		}
	}
	targets := map[string]bool{}
	for _, group := range config.GroupLineOutbounds(&graph, root) {
		refs, _ := group["outbounds"].([]string)
		for _, ref := range refs {
			id := strings.TrimPrefix(ref, "proxy-")
			if !expanded[id] {
				targets[id] = true
			}
		}
	}
	for i, l := range c.lines {
		if !targets[l.id] {
			continue
		}
		delete(targets, l.id)
		result.addLine(i+1, l)
	}
	result.unavailable += len(targets)
	for range targets {
		result.rows = append(result.rows, "未找到线路 · 不可测")
	}
	return result
}

func (s latencyScope) summary() string {
	return fmt.Sprintf("可单独测速 %d · 需连接 %d · 不可测 %d", s.candidates, s.connection, s.unavailable)
}

func (s *latencyScope) addLine(ordinal int, l lineRow) {
	status := "不可测"
	switch {
	case !l.enabled || l.emptyGroup:
		s.unavailable++
	case l.kind == config.LineTypeVPN || l.kind == config.LineTypeTailscale:
		status = "需连接"
		s.connection++
	case l.standalone:
		status = "可单独测速"
		s.candidates++
		s.targets = append(s.targets, l.id)
	default:
		status = "不可测 · 请检查线路配置"
		s.unavailable++
	}
	s.rows = append(s.rows, fmt.Sprintf("%d. %s · %s", ordinal, l.label(), status))
}

// A single row follows only the saved selection. No runtime recommendations
// are available to this offline projection, even when a tunnel is active.
type latencyExit struct {
	path   []string
	scope  latencyScope
	reason string
}

func (c catalog) latencyExit(id string) latencyExit {
	var result latencyExit
	seen := map[string]bool{}
	for {
		if seen[id] {
			result.reason = "线路组存在循环引用。"
			return result
		}
		seen[id] = true
		index := slices.IndexFunc(c.lines, func(l lineRow) bool { return l.id == id })
		if id == "" || index < 0 {
			result.reason = "找不到所选线路。"
			return result
		}
		l := c.lines[index]
		if l.kind != config.LineTypeSelector && l.kind != config.LineTypeURLTest {
			result.scope.addLine(index+1, l)
			return result
		}
		result.path = append(result.path, fmt.Sprintf("%d. %s", index+1, l.label()))
		if !l.enabled {
			result.reason = "线路组已停用。"
			return result
		}
		i := slices.IndexFunc(c.groups, func(g groupRow) bool { return g.id == id })
		if i < 0 {
			result.reason = "缺少线路组配置。"
			return result
		}
		g := c.groups[i]
		if len(g.members) == 0 {
			result.reason = "空组，请先添加成员。"
			return result
		}
		if g.automatic || l.kind == config.LineTypeURLTest {
			result.reason = "自动组暂无可用的优选结果。可在 F5 查看整组测速范围。"
			return result
		}
		if g.selected == "" || !slices.Contains(g.members, g.selected) {
			result.reason = "所选线路不在组内。"
			return result
		}
		id = g.selected
	}
}

func (e latencyExit) description() string {
	lines := []string{"按已保存的配置预览，未测速，未核实运行中的出口。"}
	if len(e.path) > 0 {
		lines = append(lines, "", strings.Join(e.path, "\n↓\n"))
	}
	if e.reason != "" {
		lines = append(lines, "", e.reason)
	} else {
		lines = append(lines, "", "单条目标", strings.Join(e.scope.rows, "\n"))
	}
	return strings.Join(lines, "\n")
}
