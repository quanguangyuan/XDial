package main

import (
	"fmt"
	"net/netip"
	"strings"

	"go4.org/netipx"
)

// Keep the typed list for editing, but compute coverage on its union. A
// redundant host inside a subnet must not increase either address count.
const maxSceneTargets = 16

type sceneTargets struct {
	blocks   []netip.Prefix
	total    uint64
	multiple bool
}

func parseSceneTargets(input string) (sceneTargets, string) {
	input = strings.TrimSpace(input)
	if input == "" {
		return sceneTargets{}, ""
	}
	parts := strings.Split(strings.ReplaceAll(input, "，", ","), ",")
	if len(parts) > maxSceneTargets {
		return sceneTargets{}, fmt.Sprintf("最多可同时查询 %d 个目标。", maxSceneTargets)
	}
	var b netipx.IPSetBuilder
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if !strings.Contains(part, "/") {
			part += "/32"
		}
		block, hint := queryPrefix(part)
		if hint != "" {
			if len(parts) > 1 {
				hint = fmt.Sprintf("第 %d 项 · %s", i+1, hint)
			}
			return sceneTargets{}, hint
		}
		b.AddPrefix(block)
	}
	set, err := b.IPSet()
	if err != nil {
		return sceneTargets{}, "无法合并目标网段。"
	}
	return sceneTargets{blocks: set.Prefixes(), total: ipv4Count(set), multiple: len(parts) > 1}, ""
}

func (q sceneTargets) count(prefixes []netip.Prefix) uint64 {
	var n uint64
	for _, target := range q.blocks {
		n += countInPrefix(target, prefixes)
	}
	return n
}
