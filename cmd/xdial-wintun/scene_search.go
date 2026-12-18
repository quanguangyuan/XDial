package main

import (
	"fmt"
	"net/netip"
	"strings"
)

// Keep the F3 identity separate from editable text. A renamed, reordered
// or replaced line must never silently select another VPN at the same index.
type sceneLineFilter struct {
	revision [32]byte
	id       string
	ordinal  int
}

func (c catalog) sceneLine(row memberChoice) (sceneLineFilter, bool) {
	if c.accountSelection(row, false).line == "" {
		return sceneLineFilter{}, false
	}
	return sceneLineFilter{revision: c.revision, id: row.id, ordinal: row.ordinal}, true
}

// Cache only disjoint candidate ranges for this dialog's configuration.
// A match never supplies a scope to the connection or authorizes a switch.
type sceneSearch struct {
	revision [32]byte
	ranges   map[string][]netip.Prefix
	line     sceneLineFilter
}

func (s *sceneSearch) prepare(c catalog, read func() (string, error)) error {
	if s.ranges != nil && s.revision == c.revision {
		return nil
	}
	lib, err := read()
	if err != nil {
		return errLibrary
	}
	p, err := c.sceneProfile(lib)
	if err != nil {
		return err
	}
	ranges := make(map[string][]netip.Prefix)
	for _, sc := range c.scenes {
		view, err := c.previewScene(p, sc.id)
		if err == errSceneUnsupported || err == errSceneLimit {
			continue
		}
		if err != nil {
			return err
		}
		ranges[sc.id] = view.program.prefixes
	}
	s.revision, s.ranges = c.revision, ranges
	return nil
}

// A dedicated token preserves name searches, including names containing IPs.
func (s *sceneSearch) filter(c catalog, all []memberChoice, query string, read func() (string, error)) (rows []memberChoice, input, hint string) {
	limited := s.line.id != ""
	if limited {
		current, ok := c.sceneLine(memberChoice{id: s.line.id, ordinal: s.line.ordinal})
		if !ok || current != s.line {
			return nil, "", "线路已变化，请重新选择线路。"
		}
	}
	var terms, values []string
	fullOnly := false
	for _, term := range strings.Fields(query) {
		if term == "覆盖=全部" {
			fullOnly = true
			continue
		}
		key, value, ok := strings.Cut(term, "=")
		if !ok || (key != "目标" && !strings.EqualFold(key, "ip")) {
			terms = append(terms, term)
			continue
		}
		if value == "" {
			return nil, "", "请填写私网 IPv4 或网段。"
		}
		values = append(values, value)
	}
	input = strings.Join(values, ",")
	targets, hint := parseSceneTargets(input)
	if hint != "" {
		return nil, "", hint
	}
	if fullOnly && targets.total == 0 {
		return nil, "", "请先输入 ip= 地址或网段。"
	}
	rows = filterNumberedRows(all, strings.Join(terms, " "), nil, false)
	if (targets.total == 0 && !limited) || len(rows) == 0 {
		return rows, input, ""
	}
	if err := s.prepare(c, read); err != nil {
		return nil, "", "配置已变化或不可用，请重新打开设置。"
	}
	matches := make([]memberChoice, 0, len(rows))
	var partial []memberChoice

	for _, row := range rows {
		prefixes := s.ranges[row.id]
		if limited {
			if _, ok := c.settingsSelection(settingsScenes, row, false); !ok || c.scenes[row.ordinal-1].vpnID != s.line.id || len(prefixes) == 0 {
				continue
			}
			if targets.total == 0 {
				row.label = fmt.Sprintf("%d 个候选网段 · %s", len(prefixes), row.label)
				matches = append(matches, row)
				continue
			}
		}
		n := targets.count(prefixes)
		if n == 0 || (fullOnly && n != targets.total) {
			continue
		}
		row.label = fmt.Sprintf("VPN 候选 %d/%d · %s", n, targets.total, row.label)
		if targets.multiple {
			if n != targets.total {
				row.label = "部分覆盖 · " + row.label
				partial = append(partial, row)
				continue
			}
			row.label = "全部覆盖 · " + row.label
		}
		matches = append(matches, row)
	}
	if targets.total == 0 {
		if len(matches) == 0 {
			return nil, "", "此线路没有匹配的 VPN 候选场景。"
		}
		return matches, "", fmt.Sprintf("%d 个候选场景 · 可搜索 ip=10.1.2.3", len(matches))
	}
	if fullOnly && len(matches) == 0 {
		return nil, input, "没有覆盖全部目标的 VPN 场景。"
	}
	if targets.multiple && len(matches)+len(partial) > 0 {
		hint = fmt.Sprintf("全部覆盖 %d · 部分覆盖 %d", len(matches), len(partial))
		if fullOnly {
			hint = fmt.Sprintf("仅看全部覆盖 · %d 个场景", len(matches))
		}
		return append(matches, partial...), input, hint
	}
	if len(matches) == 0 {
		return nil, input, "没有覆盖此目标的受支持 VPN 场景。"
	}
	return matches, input, fmt.Sprintf("%d 个候选场景 · 实际接入以连接后为准", len(matches))
}
