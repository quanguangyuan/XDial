package main

import (
	"fmt"
	"net/netip"
	"strings"
)

func mappingSummaryQuery(input string) bool { return strings.ContainsAny(input, "/,，") }

func (pair sceneComparison) canInspectMappings(input string) bool {
	if mappingSummaryQuery(input) {
		q, hint := parseSceneTargets(input)
		return hint == "" && q.total > 0 && pair.selected.program != nil
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(input))
	if err != nil {
		return false
	}
	for _, v := range []scenePreview{pair.selected, pair.current} {
		if v.program != nil {
			if hit, ok := v.program.lookup(addr); ok && hit.mapping > 0 {
				return true
			}
		}
	}
	return false
}

type mappingCount struct {
	rule  int
	vpn   bool
	count uint64
}

// Each interval has exactly one winner, even when neighboring intervals
// share the same outlet. Reserve the last slot for the default outlet.
func (p *sceneProgram) mappingCounts(q sceneTargets, bindings int) ([]mappingCount, error) {
	rows := make([]mappingCount, bindings+1)
	var total uint64
	for _, hit := range p.intervals {
		n := q.count(hit.span.Prefixes())
		if n == 0 {
			continue
		}
		i := hit.mapping - 1
		if hit.mapping == 0 {
			i = bindings
		} else if i < 0 || i >= bindings {
			return nil, errChanged
		}
		row := &rows[i]
		if row.count != 0 && (row.rule != hit.rule || row.vpn != hit.vpn) {
			return nil, errChanged
		}
		row.rule, row.vpn = hit.rule, hit.vpn
		row.count += n
		total += n
	}
	if total != q.total || total == 0 {
		return nil, errChanged
	}
	return rows, nil
}

func (pair sceneComparison) mappingReport(c catalog, lib, input string) (string, error) {
	if pair.revision != c.revision || c.checkSnapshot(lib) != nil || pair.selected.program == nil {
		return "", errChanged
	}
	q, hint := parseSceneTargets(input)
	summary := mappingSummaryQuery(input)
	if hint != "" || q.total == 0 || (!summary && !pair.canInspectMappings(input)) {
		return "", errChanged
	}
	var lines []string
	for i, v := range []scenePreview{pair.selected, pair.current} {
		if v.program == nil {
			continue
		}
		sc := c.scene(v.id)
		if sc.id == "" || (i == 1 && v.id != c.active) {
			return "", errChanged
		}
		title := "所选 · " + v.scene
		if v.id == c.active {
			title = "当前 · " + v.scene
		}
		bindings := c.mappings[v.id].bindings
		rows, err := v.program.mappingCounts(q, len(bindings))
		if err != nil {
			return "", err
		}
		if summary {
			lines = append(lines, fmt.Sprintf("%s · 共 %d 个地址", title, q.total))
		}
		for j, hit := range rows {
			if hit.count == 0 {
				continue
			}
			outlet := "直连"
			if hit.vpn {
				outlet, _ = c.cardLine(sc.vpnID)
			}
			if j == len(bindings) {
				if (sc.defaultID != "direct") != hit.vpn || (hit.vpn && sc.defaultID != sc.vpnID) {
					return "", errChanged
				}
				if summary {
					lines = append(lines, fmt.Sprintf("默认出口 → %s · %d 个地址", outlet, hit.count))
				} else {
					lines = append(lines, title+" · 默认出口（未命中映射）")
				}
				continue
			}
			if hit.rule < 1 || hit.rule > len(c.rules) {
				return "", errChanged
			}
			b, r := bindings[j], c.rules[hit.rule-1]
			if b.rule != r.id || (b.line != "direct") != hit.vpn || (hit.vpn && b.line != sc.vpnID) {
				return "", errChanged
			}
			if summary {
				lines = append(lines, fmt.Sprintf("F6 #%d → %s · %d 个地址 · F8 #%d · %s", j+1, outlet, hit.count, hit.rule, previewLabel(r.label)))
			} else {
				lines = append(lines, fmt.Sprintf("%s · F6 #%d → %s\r\nF8 #%d · %s · %s · 引用 %d 处", title, j+1, outlet, hit.rule, previewLabel(r.label), r.summary, r.refs))
			}
		}
	}
	return strings.Join(lines, "\r\n"), nil
}
