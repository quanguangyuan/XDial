package main

import (
	"fmt"
	"net/netip"
	"strings"
)

// Cache only disjoint candidate ranges for this dialog's configuration.
// A match never supplies a scope to the connection or authorizes a switch.
type sceneSearch struct {
	revision [32]byte
	ranges   map[string][]netip.Prefix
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
	*s = sceneSearch{revision: c.revision, ranges: ranges}
	return nil
}

// A dedicated token preserves name searches, including names containing IPs.
func (s *sceneSearch) filter(c catalog, all []memberChoice, query string, read func() (string, error)) (rows []memberChoice, input, hint string) {
	var terms []string
	var target netip.Prefix
	for _, term := range strings.Fields(query) {
		key, value, ok := strings.Cut(term, "=")
		if !ok || (key != "目标" && !strings.EqualFold(key, "ip")) {
			terms = append(terms, term)
			continue
		}
		if target.IsValid() {
			return nil, "", "请只填写一个目标。"
		}
		input = value
		if !strings.Contains(value, "/") {
			value += "/32"
		}
		target, hint = queryPrefix(value)
		if hint != "" {
			return nil, "", hint
		}
	}
	rows = filterNumberedRows(all, strings.Join(terms, " "), nil, false)
	if !target.IsValid() || len(rows) == 0 {
		return rows, input, ""
	}
	if err := s.prepare(c, read); err != nil {
		return nil, "", "配置已变化或不可用，请重新打开设置。"
	}
	matches := make([]memberChoice, 0, len(rows))
	total := prefixSize(target)
	for _, row := range rows {
		n := countInPrefix(target, s.ranges[row.id])
		if n == 0 {
			continue
		}
		row.label = fmt.Sprintf("VPN 候选 %d/%d · %s", n, total, row.label)
		matches = append(matches, row)
	}
	if len(matches) == 0 {
		return nil, input, "没有覆盖此目标的受支持 VPN 场景。"
	}
	return matches, input, fmt.Sprintf("%d 个候选场景 · 实际接入以连接后为准", len(matches))
}
