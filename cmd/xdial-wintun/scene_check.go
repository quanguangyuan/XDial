package main

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"github.com/kafeifei/xdial/core/config"
	"go4.org/netipx"
)

// Retain the winning binding before adjacent VPN ranges are merged. No
// profile, account data, gateway name or user query is needed for lookups.
type sceneProgram struct {
	intervals []sceneInterval
	prefixes  []netip.Prefix
}

type sceneInterval struct {
	span          netipx.IPRange
	mapping, rule int
	inverted, vpn bool
}

func (p *sceneProgram) connectable() ([]netip.Prefix, error) {
	if len(p.prefixes) == 0 {
		return nil, errSceneEmpty
	}
	return p.prefixes, nil
}

func (p *sceneProgram) lookup(addr netip.Addr) (sceneInterval, bool) {
	if !addr.Is4() || !addr.IsPrivate() {
		return sceneInterval{}, false
	}
	i := sort.Search(len(p.intervals), func(i int) bool { return !p.intervals[i].span.To().Less(addr) })
	if i == len(p.intervals) || !p.intervals[i].span.Contains(addr) {
		return sceneInterval{}, false
	}
	return p.intervals[i], true
}

func (p *sceneProgram) explain(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return "输入私网 IPv4 或网段，多个目标用逗号分隔。输入单个地址可查看规则。"
	}
	if strings.ContainsAny(input, "/,，") {
		targets, hint := parseSceneTargets(input)
		if hint != "" {
			return hint
		}
		total := targets.total
		vpn := targets.count(p.prefixes)
		return fmt.Sprintf("VPN 候选 %d / %d 个地址 · 直连 %d\r\n输入单个地址可查看匹配的规则。", vpn, total, total-vpn)
	}
	addr, err := netip.ParseAddr(input)
	if err != nil || !addr.Is4() {
		return "请输入完整的 IPv4 地址或私网 CIDR，不含域名或端口。"
	}
	if !addr.IsPrivate() {
		return "系统 VPN 仅接入私有 IPv4 地址，此地址不在候选范围内。"
	}
	row, ok := p.lookup(addr)
	if !ok {
		return "无法确认此地址的场景规则。"
	}
	origin := "未命中映射 · 默认出口"
	if row.mapping > 0 {
		origin = fmt.Sprintf("F6 第 %d 条映射 · F8 #%d", row.mapping, row.rule)
		if row.inverted {
			origin += " · 反向匹配"
		}
	}
	if !row.vpn {
		return origin + "\r\n直连 · 沿用系统网络，不加入 VPN。"
	}
	return origin + "\r\nVPN 候选 · 连接后请在「接入范围」核实。"
}

func prefixList(prefixes []netip.Prefix) string {
	var b strings.Builder
	for i, prefix := range prefixes {
		if i > 0 {
			b.WriteString("\r\n")
		}
		b.WriteString(prefix.String())
	}
	return b.String()
}

// Only labels and compiled intervals outlive the snapshot. This selection is
// deliberately separate from systemSelection, which can authorize a launch.
type scenePreview struct {
	id, scene, line string
	program         *sceneProgram
}

type sceneComparison struct {
	selected, current scenePreview
	revision          [32]byte
	comparisonIssue   string
	changes           *sceneChanges
}

func (c catalog) sceneProfile(lib string) (*config.Profile, error) {
	if c.checkSnapshot(lib) != nil {
		return nil, errChanged
	}
	raw, err := config.ProfileLibraryRuntime(lib)
	if err != nil {
		return nil, errLibrary
	}
	p, err := config.ParseProfile([]byte(raw))
	if err != nil {
		return nil, errLibrary
	}
	if p.ActiveScenarioID != c.active || len(p.Scenarios) != len(c.scenes) {
		return nil, errChanged
	}
	for i, sc := range p.Scenarios {
		if sc.ID != c.scenes[i].id {
			return nil, errChanged
		}
	}
	return p, nil
}

func (c catalog) previewScene(p *config.Profile, id string) (scenePreview, error) {
	view := *p
	view.ActiveScenarioID = id
	line, l := c.cardLine(c.scene(id).vpnID)
	vpn := view.ActiveVPNLine()
	if vpn == nil || !l.usable() || !validVPNServer(l.server) {
		return scenePreview{}, errSceneUnsupported
	}
	if vpn.ID != l.id || vpn.VPNServer != l.server {
		return scenePreview{}, errChanged
	}
	program, err := compileSceneProgram(&view)
	if err != nil {
		return scenePreview{}, err
	}
	return scenePreview{id: id, scene: c.sceneCard(id).scene, line: line, program: program}, nil
}

func (c catalog) settingsSceneCheck(lib string, row memberChoice) (sceneComparison, error) {
	if _, ok := c.settingsSelection(settingsScenes, row, false); !ok {
		return sceneComparison{}, errChanged
	}
	p, err := c.sceneProfile(lib)
	if err != nil {
		return sceneComparison{}, err
	}
	selected, err := c.previewScene(p, row.id)
	if err != nil {
		return sceneComparison{}, err
	}
	result := sceneComparison{selected: selected, revision: c.revision}
	if row.id != c.active {
		result.current, err = c.previewScene(p, c.active)
		if err == errSceneUnsupported || err == errSceneLimit {
			result.current.scene = c.sceneCard(c.active).scene
			result.comparisonIssue = err.Error()
		} else if err != nil {
			return sceneComparison{}, err
		} else {
			result.changes, err = compareScenePrefixes(selected.program.prefixes, result.current.program.prefixes)
			if err != nil {
				return sceneComparison{}, err
			}
		}
	}
	return result, nil
}

// Resolve the winning ordinal from the original program, even when adjacent
// intervals were combined into a single candidate prefix.
func (v scenePreview) binding(input string) (sceneInterval, bool) {
	if v.program == nil {
		return sceneInterval{}, false
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(input))
	if err != nil {
		return sceneInterval{}, false
	}
	return v.program.lookup(addr)
}

func (pair sceneComparison) hasMapping(input string) bool {
	a, _ := pair.selected.binding(input)
	b, _ := pair.current.binding(input)
	return a.mapping > 0 || b.mapping > 0
}

func (pair sceneComparison) mappingReport(c catalog, lib, input string) (string, error) {
	if pair.revision != c.revision || c.checkSnapshot(lib) != nil || !pair.hasMapping(input) {
		return "", errChanged
	}
	var lines []string
	for i, v := range []scenePreview{pair.selected, pair.current} {
		if v.program == nil {
			continue
		}
		hit, ok := v.binding(input)
		sc := c.scene(v.id)
		if !ok || sc.id == "" || (i == 1 && v.id != c.active) {
			return "", errChanged
		}
		title := "所选 · " + v.scene
		if v.id == c.active {
			title = "当前 · " + v.scene
		}
		if hit.mapping == 0 {
			lines = append(lines, title+" · 默认出口（未命中映射）")
			continue
		}
		bindings := c.mappings[v.id].bindings
		if hit.mapping > len(bindings) || hit.rule < 1 || hit.rule > len(c.rules) {
			return "", errChanged
		}
		b, r := bindings[hit.mapping-1], c.rules[hit.rule-1]
		if b.rule != r.id || (b.line != "direct") != hit.vpn || (hit.vpn && b.line != sc.vpnID) {
			return "", errChanged
		}
		outlet := "直连"
		if hit.vpn {
			outlet, _ = c.cardLine(b.line)
		}
		lines = append(lines, fmt.Sprintf("%s · F6 #%d → %s\r\nF8 #%d · %s · %s · 引用 %d 处", title, hit.mapping, outlet, hit.rule, previewLabel(r.label), r.summary, r.refs))
	}
	return strings.Join(lines, "\r\n"), nil
}
