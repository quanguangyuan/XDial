package main

import (
	"fmt"
	"strings"
)

func (l lineRow) vpnFields(ordinal int, uses []lineUse) []formField {
	status := formField{Label: "启用线路", Toggle: l.refs == 0, Choices: []string{"启用", "停用"}}
	server := formField{Label: "服务器", Cue: "主机名或 IPv4，可附端口", Value: l.server, ReadOnly: l.protected}
	if l.id != "" && !l.enabled {
		status.Selected = 1
	}
	if l.refs > 0 {
		if l.enabled {
			status.Label = "状态（请先移除全部引用，再停用）"
			status.ReadOnly = true
		} else {
			status.Label = "状态（保留停用可改名）"
			server.ReadOnly = true
			if !l.protected {
				server.Label = "服务器（启用或移除全部引用后可改）"
			}
		}
	}
	fields := []formField{{Label: "线路名称", Value: l.name}, server, status}
	if l.id != "" {
		fields = append(fields, formField{Label: "原线路与来源（只读）", Value: l.actionLabel(ordinal), ReadOnly: true})
	}
	if l.refs > 0 {
		// Use only projected display labels, never owner IDs, URLs or server data.
		var lines []string
		for _, use := range uses[:min(len(uses), 4)] {
			lines = append(lines, previewLabel(use.label))
		}
		if l.refs > len(lines) {
			lines = append(lines, fmt.Sprintf("另有 %d 处", l.refs-len(lines)))
		}
		fields = append(fields, formField{Label: fmt.Sprintf("直接引用 %d 处 · F3 → 选择此线路 → 查看引用", l.refs), Value: strings.Join(lines, "\r\n"), ReadOnly: true, Multiline: true})
	}
	return fields
}

func (l lineRow) readVPNFields(e *catalogEdit, fields []formField) bool {
	selected := fields[2].Selected
	if selected < 0 || selected > 1 || (l.refs > 0 && l.enabled && selected != 0) {
		return false
	}
	if (l.protected || l.refs > 0 && !l.enabled) && fields[1].Value != l.server {
		return false
	}
	e.name, e.server, e.enabled = fields[0].Value, fields[1].Value, selected == 0
	return true
}
