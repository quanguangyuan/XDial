package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

func automaticStatus() string {
	switch {
	case !tray.catalog.automatic:
		return "手动选择"
	case previewOnly():
		return "自动 · 仅离线模拟"
	case !tray.catalog.hasWifi:
		return "自动 · 未设置 Wi-Fi"
	case tray.phase != trayIdle:
		return "自动 · 已暂停"
	case wifi.status != "":
		return wifi.status
	case !wifi.armed:
		return "自动 · 待开启本次 Wi-Fi 读取"
	default:
		return "正在判断 Wi-Fi"
	}
}
func automaticMenu() {
	if tray.menu || formDraft != nil {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false; refreshTray() }()
	c := tray.catalog
	locked := !tray.canStart() || c.active == ""
	toggle := "开启自动场景"
	if c.automatic {
		toggle = "关闭自动场景"
	}
	items := []menuItem{{title: automaticStatus(), disabled: true}, {title: toggle, checked: c.automatic, disabled: locked},
		{title: "本次打开期间读取已连接 Wi-Fi…", disabled: locked || previewOnly() || !c.automatic || !c.hasWifi || wifi.armed || tray.phase != trayIdle},
		{title: "离线模拟匹配…", disabled: len(c.scenes) == 0}, {}}
	for i, sc := range c.scenes {
		items = append(items, menuItem{title: fmt.Sprintf("%d. %s · 编辑匹配条件…", i+1, sc.name), disabled: locked || c.mappings[sc.id].remote})
	}
	i := pick(items)
	if i < 0 {
		return
	}
	switch i {
	case 1:
		if err := applyChange(catalogEdit{op: "automatic", enabled: !c.automatic}); err != nil {
			showError(err)
			return
		}
		resetWifi()
		if !c.automatic && !previewOnly() {
			message("自动场景", "已保存偏好。请在 F9 设置匹配条件并开启本次 Wi-Fi 读取。不会自动拨号。", 0x40)
		}
		return
	case 2:
		if message("读取已连接 Wi-Fi", "仅在面板可见且断开时，每 10 秒读取一次当前 Wi-Fi 名称。Windows 可能请求位置权限。命中后保存场景，不自动连接。关闭自动、切换配置库或退出后停止。", 0x134) {
			wifi = wifiSession{armed: true}
		}
		return
	}
	lib, err := currentLibrary()
	if err != nil {
		showError(err)
		return
	}
	p, err := c.policy(lib)
	if err != nil {
		showError(err)
		return
	}
	if i == 3 {
		fields := []formField{{Label: "模拟 Wi-Fi 名称"}, {Label: "模拟出口地区（两位字母，可留空）"}}
		if !editForm(tray.hwnd, "离线模拟", "仅模拟自动模式，输入不保存，不查询网络或切换场景。", fields) {
			return
		}
		result, err := p.pick(fields[0].Value, fields[1].Value)
		if err != nil {
			showError(err)
			return
		}
		text := "没有对应场景，保持当前选择。"
		if result.ID != "" {
			source := "Wi-Fi"
			if result.Reason == "country" {
				source = "出口地区"
			}
			text = source + " 匹配场景“" + c.scene(result.ID).name + "”。仅模拟，未切换。"
		}
		message("模拟结果", text, 0x40)
		return
	}
	sc := c.scenes[i-5]
	var names, codes []string
	for _, s := range p.scenes {
		if s.ID == sc.id {
			names = s.MatchSSIDs
		}
	}
	for code, id := range p.regions {
		if id == sc.id {
			codes = append(codes, code)
		}
	}
	slices.Sort(codes)
	fields := []formField{{Label: "Wi-Fi 名称（每行一个，区分大小写）", Value: strings.Join(names, "\r\n"), Multiline: true}, {Label: "地区（两位字母，逗号分隔，* 表示其他）", Value: strings.Join(codes, ", ")}}
	for editForm(tray.hwnd, "匹配条件 · "+sc.name, "Wi-Fi 优先。地区目前仅供离线模拟。清空并保存可解除关联。", fields) {
		err := applyChange(catalogEdit{op: "activation", id: sc.id, ssids: fields[0].Value, regions: fields[1].Value})
		if err == nil {
			return
		}
		showError(err)
		if errors.Is(err, errChanged) {
			reloadCatalog()
			return
		}
		if errors.Is(err, errLocked) {
			return
		}
	}
}
