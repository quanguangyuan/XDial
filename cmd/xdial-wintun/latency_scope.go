package main

import (
	"fmt"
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
	rows                                []string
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
		status := "不可测"
		switch {
		case !l.enabled || l.emptyGroup:
			result.unavailable++
		case l.kind == config.LineTypeVPN || l.kind == config.LineTypeTailscale:
			status = "需连接"
			result.connection++
		case l.standalone:
			status = "可单独测速"
			result.candidates++
		default:
			status = "不可测 · 请检查线路配置"
			result.unavailable++
		}
		result.rows = append(result.rows, fmt.Sprintf("%d. %s · %s", i+1, l.label(), status))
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
