package main

import "fmt"

func (c catalog) sceneLabel(sc sceneRow) string {
	label := sc.name
	m := c.mappings[sc.id]
	if m.source != "" {
		label += " · " + m.source
	}
	if m.remote {
		label += " · 订阅只读"
	}
	return label
}

func (c catalog) sceneChoices() []memberChoice {
	numbers := c.lineNumbers()
	lines := make(map[string]lineRow, len(c.lines))
	for _, l := range c.lines {
		lines[l.id] = l
	}
	rows := make([]memberChoice, 0, len(c.scenes))
	for n, sc := range c.scenes {
		outlet := "未指定"
		switch {
		case sc.subscriptionDefault:
			outlet = "订阅出口（只读）"
		case numbers[sc.defaultID] != "":
			outlet = "F3 " + numbers[sc.defaultID] + " · " + lines[sc.defaultID].label()
		case sc.defaultID != "":
			outlet = "线路未找到"
		}
		vpn := "无"
		if sc.vpnID != "" {
			l, ok := lines[sc.vpnID]
			if !ok {
				vpn = "线路未找到"
			} else {
				vpn = "VPN F3 " + numbers[sc.vpnID]
				if sc.subscriptionDefault || sc.vpnID != sc.defaultID {
					vpn += " · " + l.name
				}
				if !l.usable() {
					vpn += "（不可拨）"
				}
			}
		}
		label := fmt.Sprintf("%s · 默认 %s · 单目标 %s · %d 条绑定", c.sceneLabel(sc), outlet, vpn, sc.bindings)
		rows = append(rows, memberChoice{sc.id, label, n + 1})
	}
	return rows
}

func (c catalog) sceneAllowed(op, id string) bool {
	if id == "" {
		return false
	}
	switch op {
	case "select":
		return true
	case "edit", "copy", "move":
		return !c.mappings[id].remote
	case "remove":
		return id != c.active && !c.mappings[id].remote
	}
	return false
}

// Use the full F2 ordinal, even when a search hides other scenes with the same name.
func (c catalog) sceneRemovalSummary(id string) (string, bool) {
	if !c.sceneAllowed("remove", id) {
		return "", false
	}
	for i, sc := range c.scenes {
		if sc.id != id {
			continue
		}
		a := sc.activation
		if a.invalidRegions {
			return "", false
		}
		text := fmt.Sprintf("删除 F2 第 %d 项“%s”？\n\n同时移除 %d 条规则映射、%d 个不同的 Wi-Fi 名称和 %d 条地区条件。", i+1, c.sceneLabel(sc), sc.bindings, a.wifi, a.regions)
		if a.regionFallback {
			text += "\n其中包含未单独指定地区的兜底条件。"
		}
		if a.conflicts > 0 {
			text += fmt.Sprintf("\n有 %d 个 Wi-Fi 名称重复，删除后自动匹配结果可能改变。", a.conflicts)
		}
		return text + "\n\n保留共享规则、线路组和线路。其他场景及其条件、当前选择和自动选择设置不变。", true
	}
	return "", false
}
