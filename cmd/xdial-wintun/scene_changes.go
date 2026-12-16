package main

import (
	"fmt"
	"net/netip"
	"strings"

	"go4.org/netipx"
)

// Compare address membership, independent of line identity or CIDR boundaries.
// Compute once from the two compiled snapshots. Never pass a difference to a dial.
type sceneChanges struct{ added, removed []netip.Prefix }

func compareScenePrefixes(selected, current []netip.Prefix) (*sceneChanges, error) {
	difference := func(from, subtract []netip.Prefix) ([]netip.Prefix, error) {
		var b netipx.IPSetBuilder
		for _, p := range from {
			b.AddPrefix(p)
		}
		for _, p := range subtract {
			b.RemovePrefix(p)
		}
		set, err := b.IPSet()
		if err != nil {
			return nil, errSceneUnsupported
		}
		return set.Prefixes(), nil
	}
	added, err := difference(selected, current)
	if err != nil {
		return nil, err
	}
	removed, err := difference(current, selected)
	if err != nil {
		return nil, err
	}
	return &sceneChanges{added: added, removed: removed}, nil
}

type sceneChangeView struct {
	scope, addedTitle, added, removedTitle, removed string
}

func (changes *sceneChanges) view(input string) sceneChangeView {
	input = strings.TrimSpace(input)
	var target netip.Prefix
	v := sceneChangeView{scope: "全部私网 · 输入地址或网段可筛选"}
	if input != "" {
		if strings.Contains(input, "/") {
			target, _ = queryPrefix(input)
		} else if addr, err := netip.ParseAddr(input); err == nil && addr.Is4() && addr.IsPrivate() {
			target = netip.PrefixFrom(addr, 32)
		}
		if !target.IsValid() {
			return sceneChangeView{scope: "请填写有效的私网地址或网段。"}
		}
		v.scope = "仅看输入范围 · 清空可查看全部"
	}
	// Clip both the displayed CIDRs and the address totals to the query.
	describe := func(label string, blocks []netip.Prefix) (string, string) {
		var count uint64
		var shown []netip.Prefix
		for _, block := range blocks {
			if target.IsValid() {
				if !block.Overlaps(target) {
					continue
				}
				if block.Bits() < target.Bits() {
					block = target
				}
			}
			count += prefixSize(block)
			shown = append(shown, block)
		}
		if count == 0 {
			return label + " · 0 个地址", "无"
		}
		return fmt.Sprintf("%s · %d 个地址", label, count), prefixList(shown)
	}
	v.addedTitle, v.added = describe("新增", changes.added)
	v.removedTitle, v.removed = describe("移出", changes.removed)
	return v
}
