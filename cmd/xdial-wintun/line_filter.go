package main

import "strings"

// The saved direct reference index covers scene defaults, mappings, group
// members and downloads. Expanded paths must not count as direct uses.
func (c catalog) filterLines(all []memberChoice, query string) []memberChoice {
	var origins map[string]vpnChoice
	return filterCatalogRows(all, query, []string{"协议", "状态", "引用", "单目标"}, func(row memberChoice, key, value string) bool {
		l := c.lines[row.ordinal-1]
		switch key {
		case "单目标":
			if origins == nil {
				origins = c.sceneVPNOrigins()
			}
			for _, u := range c.lineUses[l.id] {
				if !origins[u.owner].matchesUse(l.id, u) {
					continue
				}
				if value == "来源" || value == "默认" && u.kind == "default" || value == "映射" && u.kind == "mapping" {
					return true
				}
			}
		case "协议":
			return value != "" && strings.EqualFold(string(l.kind), value)
		case "状态":
			switch value {
			case "启用":
				return l.enabled
			case "停用":
				return !l.enabled
			case "空组":
				return l.emptyGroup
			case "可选":
				return l.canStartScene()
			case "可拨":
				return l.usable()
			}
		case "引用":
			uses := c.lineUses[l.id]
			switch value {
			case "无", "未使用":
				return len(uses) == 0
			case "有":
				return len(uses) > 0
			}
			for _, use := range uses {
				switch use.kind {
				case "default":
					if value == "默认" {
						return true
					}
				case "mapping":
					if value == "映射" {
						return true
					}
				case "group":
					if value == "组" {
						return true
					}
				case "":
					if value == "下载" {
						return true
					}
				}
			}
		}
		return false
	})
}
