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

const scenePageSize = 12

type sceneChoice struct {
	op    string
	scene sceneRow
}

// Keep switching separate from managing a scene. The user must enter edit
// or delete mode explicitly, even if the filter leaves just one match.
func browseScenes(c catalog, current func() bool, menu func([]menuItem) int, search func(string) string) sceneChoice {
	all := c.sceneChoices()
	op, query := "select", ""
	rows, offset := all, 0
	for current() {
		title := "选择场景 · 手动选择会关闭自动模式"
		if op == "edit" {
			title = "编辑场景 · 保存不切换场景"
		} else if op == "copy" {
			title = "复制本地场景 · 不切换场景"
		} else if op == "move" {
			title = "调整场景顺序 · 按完整列表移动，订阅场景位置固定"
		} else if op == "remove" {
			title = "删除场景 · 当前场景和订阅场景不可删除"
		}
		items := []menuItem{{title: title, disabled: true}, {title: fmt.Sprintf("搜索场景…（%d/%d）", len(rows), len(all))}, {title: "清除搜索", disabled: query == ""}}
		if op == "select" {
			items = append(items, menuItem{title: "新建场景…"}, menuItem{title: "编辑场景…", disabled: len(all) == 0}, menuItem{title: "删除其他场景…", disabled: len(all) < 2}, menuItem{title: "复制场景…", disabled: len(all) == 0}, menuItem{title: "调整场景顺序…", disabled: len(all) < 2})
		} else {
			items = append(items, menuItem{title: "返回场景列表"})
		}
		nav := len(items)
		activePage := -1
		target := "当前场景不在结果中"
		for i, r := range rows {
			if r.id == c.active {
				activePage = i - i%scenePageSize
				target = fmt.Sprintf("定位当前场景 · F2 #%d", r.ordinal)
				break
			}
		}
		if len(rows) <= scenePageSize && query != "" && activePage < 0 && c.active != "" {
			items[0].title += " · " + target
		}
		if len(rows) > scenePageSize {
			items = append(items, menuItem{title: "上一页", disabled: offset == 0},
				menuItem{title: fmt.Sprintf("下一页（当前 %d/%d）", offset/scenePageSize+1, (len(rows)+scenePageSize-1)/scenePageSize), disabled: offset+scenePageSize >= len(rows)},
				menuItem{title: target, disabled: activePage < 0 || activePage == offset})
		}
		items = append(items, menuItem{})
		start := len(items)
		page := rows[offset:min(offset+scenePageSize, len(rows))]
		for _, r := range page {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", r.ordinal, r.label), checked: r.id == c.active, disabled: !c.sceneAllowed(op, r.id)})
		}
		if len(rows) == 0 {
			items = append(items, menuItem{title: "没有匹配的场景", disabled: true})
		}
		i := menu(items)
		if !current() || i < 0 || i >= len(items) || items[i].disabled || items[i].title == "" {
			break
		}
		if i >= start {
			return sceneChoice{op, c.scenes[page[i-start].ordinal-1]}
		}
		if i >= nav {
			switch i - nav {
			case 0:
				offset -= scenePageSize
			case 1:
				offset += scenePageSize
			case 2:
				offset = activePage
			}
			continue
		}
		switch i {
		case 1:
			if next := search(query); next != query {
				if !current() {
					return sceneChoice{}
				}
				query, rows, offset = next, c.filterScenes(all, next), 0
			}
		case 2:
			query, rows, offset = "", all, 0
		case 3:
			if op == "select" {
				return sceneChoice{op: "new"}
			}
			op = "select"
		case 4:
			op = "edit"
		case 5:
			op = "remove"
		case 6:
			op = "copy"
		case 7:
			op = "move"
		}
	}
	return sceneChoice{}
}
