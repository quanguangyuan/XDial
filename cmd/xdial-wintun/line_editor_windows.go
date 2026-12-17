package main

import (
	"github.com/kafeifei/xdial/core/config"
	"slices"
)

func addEndpoint() {
	var items []menuItem
	for _, name := range lineTitles {
		items = append(items, menuItem{title: name})
	}
	items = append(items, menuItem{}, menuItem{title: "我的云主机…"})
	n := pickForWindow(dialogOwner(), items)
	if n < 0 || n == len(lineKinds) {
		return
	}
	if n == 0 {
		showVPNForm(lineRow{}, 0, editForm, applyChange)
		return
	}
	if n == len(lineKinds)+1 {
		endpointForm(config.LineTypeShadowsocks, "", true)
		return
	}
	if n < len(lineKinds) {
		endpointForm(lineKinds[n], "", false)
	}
}
func endpointForm(k config.LineType, id string, cloud bool) {
	if !tray.canStart() || !editableEndpoint(k) {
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
			showError(errSceneUnsupported)
			return
		}
		l = *old
	}
	title := "添加 " + protocolTitle(k)
	if id != "" {
		title = "编辑 " + protocolTitle(k)
	}
	hint := "保存到本地加密配置库。添加后请在场景中指定使用这条线路的规则。"
	if k == config.LineTypeTailscale {
		hint = "仅保存出口与 DNS 设置。此版本尚不支持 Tailscale 注册和接入。"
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
