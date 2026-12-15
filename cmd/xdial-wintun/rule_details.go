package main

import (
	"fmt"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

// Project counts only. Never retain matching text, native JSON or fetch URLs.
func ruleSummary(r config.RuleSet) string {
	kind := "其他规则"
	switch r.Type {
	case config.RuleSetTypeManual:
		kind = "手动规则"
	case config.RuleSetTypeGroup:
		kind = "组合规则"
	case config.RuleSetTypeURL:
		kind = "远程规则"
	case config.RuleSetTypeApplication:
		kind = "应用规则"
	case config.RuleSetTypeNative:
		kind = "原生规则"
	}
	state := "已停用"
	if r.Enabled {
		state = "已启用"
	}
	parts := []string{kind, state}
	if r.Invert {
		parts = append(parts, "排除匹配")
	}
	if r.NoResolve {
		parts = append(parts, "不主动解析")
	}
	for _, v := range []struct {
		name  string
		count int
	}{{"域名", len(r.Domains)}, {"网段", len(r.CIDRs)}, {"应用", len(r.Applications)}, {"进程", len(r.Processes)}, {"子条件", len(r.Conditions)}} {
		if v.count > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", v.name, v.count))
		}
	}
	return strings.Join(parts, " · ")
}

func (c catalog) mappingDetails(sc sceneRow, index int) ([]string, []lineUse) {
	m := c.mappings[sc.id]
	if index < 0 || index >= len(m.bindings) {
		return nil, nil
	}
	b := m.bindings[index]
	for i, r := range c.rules {
		if r.id != b.rule {
			continue
		}
		uses := c.ruleUses(r.id)
		scenes := map[string]bool{}
		for _, use := range uses {
			scenes[use.owner] = true
		}
		heading := fmt.Sprintf("%s · 映射 %d → %s", c.sceneLabel(sc), index+1, c.line(b.line).label())
		if b.conditions > 0 {
			heading += fmt.Sprintf(" · 选用 %d 个条件", b.conditions)
		}
		return []string{heading, fmt.Sprintf("F8 第 %d 条 · %s", i+1, r.label), r.summary, fmt.Sprintf("已保存 · %d 个场景 · %d 处映射", len(scenes), len(uses))}, uses
	}
	return nil, nil
}
