package main

import (
	"fmt"
	"net/netip"

	"go4.org/netipx"
)

// Compute once from the two compiled snapshots. Never pass a difference to a dial.
type sceneChanges struct {
	added, removed, switched []netip.Prefix
	direction                string
}

func subtractScenePrefixes(from, subtract []netip.Prefix) ([]netip.Prefix, error) {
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

func compareScenePrefixes(selected, current []netip.Prefix) (*sceneChanges, error) {
	added, err := subtractScenePrefixes(selected, current)
	if err != nil {
		return nil, err
	}
	removed, err := subtractScenePrefixes(current, selected)
	if err != nil {
		return nil, err
	}
	return &sceneChanges{added: added, removed: removed}, nil
}

// Both previews have passed the single-VPN compiler check. Only shared
// candidates can move between lines. Compare IDs, never display names.
func (c catalog) compareSceneVPN(selected, current scenePreview) (*sceneChanges, error) {
	changes, err := compareScenePrefixes(selected.program.prefixes, current.program.prefixes)
	if err != nil {
		return nil, err
	}
	from, to := c.scene(current.id).vpnID, c.scene(selected.id).vpnID
	numbers := c.lineNumbers()
	if numbers[from] == "" || numbers[to] == "" {
		return nil, errChanged
	}
	if from != to {
		// selected minus newly added is the intersection of the two VPN sets.
		changes.switched, err = subtractScenePrefixes(selected.program.prefixes, changes.added)
		if err != nil {
			return nil, err
		}
		changes.direction = fmt.Sprintf("F3 %s → F3 %s", numbers[from], numbers[to])
	}
	return changes, nil
}

type sceneChangeView struct {
	scope, addedTitle, added, removedTitle, removed string
	switchedTitle, switched, direction              string
}

// Clip both the displayed CIDRs and the address totals to the query.
func describeSceneRanges(targets sceneTargets, label string, blocks []netip.Prefix) (string, string) {
	var count uint64
	var shown []netip.Prefix
	query := targets.blocks
	if targets.total == 0 {
		query = privateRanges
	}
	for _, target := range query {
		for _, block := range blocks {
			if !block.Overlaps(target) {
				continue
			}
			if block.Bits() < target.Bits() {
				block = target
			}
			count += prefixSize(block)
			shown = append(shown, block)
		}
	}
	if count == 0 {
		return label + " · 0 个地址", "无"
	}
	return fmt.Sprintf("%s · %d 个地址", label, count), prefixList(shown)
}

// Both lists refer to the selected scene. Compute the complement once per
// dialog from the compiled decision, including rule order and inversion.
type sceneRanges struct{ vpn, direct []netip.Prefix }
type sceneRangeView struct{ vpnTitle, vpn, directTitle, direct string }

func (p *sceneProgram) ranges() (*sceneRanges, error) {
	direct, err := subtractScenePrefixes(privateRanges, p.prefixes)
	if err != nil {
		return nil, err
	}
	return &sceneRanges{vpn: p.prefixes, direct: direct}, nil
}

func (r *sceneRanges) view(input string) sceneRangeView {
	targets, hint := parseSceneTargets(input)
	if hint != "" {
		return sceneRangeView{}
	}
	var v sceneRangeView
	v.vpnTitle, v.vpn = describeSceneRanges(targets, "VPN 候选", r.vpn)
	v.directTitle, v.direct = describeSceneRanges(targets, "直连", r.direct)
	return v
}

func (changes *sceneChanges) view(input string) sceneChangeView {
	targets, hint := parseSceneTargets(input)
	if hint != "" {
		return sceneChangeView{scope: "请填写有效的私网地址或网段。"}
	}
	v := sceneChangeView{scope: "全部私网 · 输入地址或网段可筛选"}
	if targets.total > 0 {
		v.scope = "仅看输入范围 · 清空可查看全部"
	}
	v.addedTitle, v.added = describeSceneRanges(targets, "新增", changes.added)
	v.removedTitle, v.removed = describeSceneRanges(targets, "移出", changes.removed)
	v.switchedTitle, v.switched = describeSceneRanges(targets, "换线", changes.switched)
	if len(changes.switched) > 0 && (targets.total == 0 || targets.count(changes.switched) > 0) {
		v.direction = changes.direction
	}
	return v
}
