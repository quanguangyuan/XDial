package main

import (
	"github.com/kafeifei/xdial/core/config"
	"slices"
)

func endpointForm(k config.LineType, id string, cloud bool) {
	if !tray.canEdit() || !editableEndpoint(k) {
		return
	}
	var l config.Line
	if id != "" {
		lib, e := currentLibrary()
		if e != nil || tray.catalog.checkSnapshot(lib) != nil {
			showError(errChanged)
			return
		}
		raw, e := config.ProfileLibraryRuntime(lib)
		if e != nil {
			showError(errLibrary)
			return
		}
		p, e := config.ParseRuntimeProfile([]byte(raw))
		if e != nil {
			showError(errLibrary)
			return
		}
		old := p.FindLine(id)
		if old == nil || old.Type != k || len(old.NativeOptions) > 0 || old.AllowInsecure || k == config.LineTypeShadowsocks && !slices.Contains(ssMethods, old.SSMethod) {
			showError(errLineNotEditable)
			return
		}
		l = *old
	}
	title := "添加 " + protocolTitle(k)
	if id != "" {
		title = "编辑 " + protocolTitle(k)
	}
	hint := ""
	if k == config.LineTypeTailscale {
		hint = "仅保存出口节点与 MagicDNS 设置。Windows 版暂不支持 Tailscale 登录和接入，使用它的场景无法连接。"
	}
	if cloud {
		title = "我的云主机"
		l.Name = title
		hint = "接入已经部署的 Shadowsocks 服务器。不会登录主机或部署服务。"
	}
	fields := endpointFields(k, l)
	defer clear(fields)
	for editForm(dialogOwner(), title, hint, fields) {
		if e := applyChange(catalogEdit{op: "endpoint", id: id, protocol: k, fields: fields}); e != nil {
			showError(e)
			if e == errChanged || e == errLocked {
				return
			}
			if len(fields) == 5 {
				fields[3].Value = ""
			}
			continue
		}
		return
	}
}
