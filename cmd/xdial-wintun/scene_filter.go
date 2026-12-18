package main

import (
	"strconv"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

// The effective single-host VPN can come from a binding, independently of
// the scene default. Use the existing worker projection without dialing.
func (c catalog) filterScenes(all []memberChoice, query string) []memberChoice {
	lines := make(map[string]lineRow, len(c.lines))
	numbers := c.lineNumbers()
	for _, l := range c.lines {
		lines[l.id] = l
	}
	return filterCatalogRows(all, query, []string{"来源", "默认", "vpn", "映射"}, func(row memberChoice, key, value string) bool {
		sc := c.scenes[row.ordinal-1]
		switch key {
		case "来源":
			remote := c.mappings[sc.id].remote
			return value == "订阅" && remote || value == "本地" && !remote
		case "默认":
			if sc.subscriptionDefault {
				return value == "订阅"
			}
			if sc.defaultID == "" {
				return value == "无"
			}
			line := lines[sc.defaultID]
			switch value {
			case "直连":
				return line.kind == config.LineTypeDirect
			case "组":
				return line.kind == config.LineTypeSelector || line.kind == config.LineTypeURLTest
			case "不可选":
				return !line.canStartScene()
			}
			return value != "" && (numbers[sc.defaultID] == value || strings.EqualFold(string(line.kind), value))
		case "vpn":
			switch value {
			case "无":
				return sc.vpnID == ""
			case "可拨":
				return sc.vpnID != "" && lines[sc.vpnID].usable()
			case "不可拨":
				return sc.vpnID != "" && !lines[sc.vpnID].usable()
			default:
				return value != "" && numbers[sc.vpnID] == value
			}
		case "映射":
			return value == "有" && sc.bindings > 0 || value == "无" && sc.bindings == 0
		}
		return false
	})
}

// F2 and F6 refer to the complete F3 list, including disabled lines.
func (c catalog) lineNumbers() map[string]string {
	numbers := make(map[string]string, len(c.lines))
	for i, l := range c.lines {
		if l.id != "" {
			numbers[l.id] = "#" + strconv.Itoa(i+1)
		}
	}
	return numbers
}
