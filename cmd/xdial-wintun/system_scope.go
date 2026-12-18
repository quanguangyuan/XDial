package main

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"

	"github.com/kafeifei/xdial/core/config"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/route/rule"
	"go4.org/netipx"
)

const maxScenePrefixes = 512

var errSceneLimit = errors.New("场景网段过多，请简化 IPv4 规则后再连接。")
var errSceneUnsupported = errors.New("请在 F6 绑定手动 IPv4 网段，仅使用当前 VPN 和直连。暂不支持域名、应用、订阅或多线路。")
var errSceneEmpty = errors.New("所选场景没有分配给此 VPN 的私网 IPv4 网段。")

func (sel systemSelection) sceneScope(c catalog, lib string) ([]netip.Prefix, error) {
	plan, err := sel.sceneProgram(c, lib)
	if err != nil {
		return nil, err
	}
	return plan.connectable()
}

func (sel systemSelection) sceneProgram(c catalog, lib string) (*sceneProgram, error) {
	if sel.server == "" || sel != c.systemSelection(false) || c.checkSnapshot(lib) != nil {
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
	l := p.ActiveVPNLine()
	if p.ActiveScenarioID != sel.scene || l == nil || l.ID != sel.line || l.VPNServer != sel.server {
		return nil, errChanged
	}
	return compileSceneProgram(p)
}

func sceneVPNPrefixes(p *config.Profile) ([]netip.Prefix, error) {
	plan, err := compileSceneProgram(p)
	if err != nil {
		return nil, err
	}
	return plan.connectable()
}

// The shared compiler verifies each binding, its order, CIDRs, inversion and
// final outlet. Between consecutive CIDR boundaries every address has the
// same result, so ask sing-box once per interval, never once per host.
func compileSceneProgram(p *config.Profile) (*sceneProgram, error) {
	if p == nil {
		return nil, errSceneUnsupported
	}
	sc := p.ActiveScenario()
	if sc == nil {
		return nil, errSceneUnsupported
	}
	if len(sc.Bindings) > 128 {
		return nil, errSceneLimit
	}
	count := 0
	for _, b := range sc.Bindings {
		if r := p.FindRuleSet(b.RuleSetID); r != nil {
			count += len(r.CIDRs)
		}
	}
	if count > maxScenePrefixes {
		return nil, errSceneLimit
	}
	if _, err := compileScopePolicy(p, false); err != nil {
		return nil, errSceneUnsupported
	}
	var edges []netip.Addr
	add := func(block netip.Prefix) {
		r := netipx.RangeOfPrefix(block)
		edges = append(edges, r.From())
		if end := r.To().Next(); end.IsValid() {
			edges = append(edges, end)
		}
	}
	for _, block := range privateRanges {
		add(block)
	}
	ordinals := make(map[string]int, len(p.RuleSets))
	for i, r := range p.RuleSets {
		ordinals[r.ID] = i + 1
	}
	var matches []func(*adapter.InboundContext) bool
	for _, b := range sc.Bindings {
		r := p.FindRuleSet(b.RuleSetID)
		for _, raw := range r.CIDRs {
			add(netip.MustParsePrefix(raw))
		}
		item, err := rule.NewDefaultHeadlessRule(context.Background(), option.DefaultHeadlessRule{IPCIDR: r.CIDRs, Invert: r.Invert})
		if err != nil {
			return nil, errSceneUnsupported
		}
		matches = append(matches, item.Match)
	}
	slices.SortFunc(edges, netip.Addr.Compare)
	edges = slices.Compact(edges)
	var allowed netipx.IPSetBuilder
	program := new(sceneProgram)
	for i, addr := range edges[:len(edges)-1] {
		if !addr.IsPrivate() {
			continue
		}
		interval := sceneInterval{span: netipx.IPRangeFrom(addr, edges[i+1].Prev()), vpn: sc.DefaultLineID != "direct"}
		for j, match := range matches {
			var meta adapter.InboundContext
			meta.Destination.Addr = addr
			if match(&meta) {
				binding := sc.Bindings[j]
				interval.vpn = binding.LineID != "direct"
				interval.mapping = j + 1
				interval.rule = ordinals[binding.RuleSetID]
				interval.inverted = p.RuleSets[interval.rule-1].Invert
				break
			}
		}
		program.intervals = append(program.intervals, interval)
		if interval.vpn {
			allowed.AddRange(interval.span)
		}
	}
	set, err := allowed.IPSet()
	if err != nil {
		return nil, errSceneUnsupported
	}
	program.prefixes = set.Prefixes()
	if len(program.prefixes) > maxScenePrefixes {
		return nil, errSceneLimit
	}
	return program, nil
}

// Only the canonical private capture ranges cross the worker boundary.
// The original gateway-only payload has no newline. A present but empty
// scope must never silently select the unrestricted gateway mode.
func scopedGateway(server string, prefixes []netip.Prefix) string {
	if len(prefixes) == 0 {
		return "\n"
	}
	var b strings.Builder
	b.WriteString(server)
	for _, p := range prefixes {
		b.WriteByte('\n')
		b.WriteString(p.String())
	}
	return b.String()
}
func parseGateway(payload string) (string, []netip.Prefix, error) {
	server, scope, limited := strings.Cut(payload, "\n")
	if !validVPNServer(server) {
		return "", nil, errChanged
	}
	if !limited {
		return server, nil, nil
	}
	var b netipx.IPSetBuilder
	n := 0
	for raw := range strings.SplitSeq(scope, "\n") {
		p, e := netip.ParsePrefix(raw)
		n++
		if e != nil || n > maxScenePrefixes || checkRoute(p, netip.IPv4Unspecified(), nil) != nil {
			return "", nil, errChanged
		}
		b.AddPrefix(p)
	}
	set, e := b.IPSet()
	if e != nil {
		return "", nil, errChanged
	}
	ranges := set.Prefixes()
	if len(ranges) == 0 || scopedGateway(server, ranges) != payload {
		return "", nil, errChanged
	}
	return server, ranges, nil
}
