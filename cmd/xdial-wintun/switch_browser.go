package main

import "fmt"

// Keep the eligibility of each original F2 row, including unavailable scenes
// that can be compared but must never be committed. Scan the library once.
type switchBrowser struct {
	all         []memberChoice
	eligibility []error
}

func (c catalog) switchBrowser(view trayView) switchBrowser {
	lines := make(map[string]lineRow, len(c.lines))
	for _, l := range c.lines {
		lines[l.id] = l
	}
	current := c.selected()
	b := switchBrowser{all: c.sceneChoices(), eligibility: make([]error, len(c.scenes))}
	for i, sc := range c.scenes {
		reason := switchEligibility(view, current, lines[sc.vpnID])
		b.eligibility[i] = reason
		status := "可沿用当前 VPN"
		switch reason {
		case errSwitchLogin:
			status = "需重新登录"
		case errSwitchUnavailable:
			status = "无可用 VPN"
		case errSwitchExpired:
			status = "仅供查看"
		}
		b.all[i].label = status + " · " + b.all[i].label
	}
	return b
}

const switchPageSize = 12

func (b switchBrowser) page(c catalog, query string, reuse bool, offset int) ([]memberChoice, int) {
	rows := c.filterScenes(b.all, query)
	if reuse {
		out := rows[:0]
		for _, r := range rows {
			if b.eligibility[r.ordinal-1] == nil {
				out = append(out, r)
			}
		}
		rows = out
	}
	if offset < 0 || offset >= len(rows) {
		return nil, len(rows)
	}
	return rows[offset:min(offset+switchPageSize, len(rows))], len(rows)
}

func chooseOnlineScene(c catalog, view trayView, live func() bool, menu func([]menuItem) int, search func(string) string) (sceneRow, error) {
	b := c.switchBrowser(view)
	query, reuse, offset := "", false, 0
	for live() {
		rows, total := b.page(c, query, reuse, offset)
		items := []menuItem{
			{title: "仅同一 VPN 可保留连接 · 不应用完整分流", disabled: true},
			{title: fmt.Sprintf("搜索场景…（%d/%d）", total, len(b.all))},
			{title: "清除搜索", disabled: query == ""},
			{title: "仅看可沿用当前 VPN", checked: reuse},
		}
		if total > switchPageSize {
			items = append(items, menuItem{title: "上一页", disabled: offset == 0}, menuItem{title: fmt.Sprintf("下一页（当前 %d/%d）", offset/switchPageSize+1, (total+switchPageSize-1)/switchPageSize), disabled: offset+len(rows) >= total})
		}
		items = append(items, menuItem{})
		start := len(items)
		for _, r := range rows {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", r.ordinal, r.label), checked: r.id == c.active})
		}
		if total == 0 {
			items = append(items, menuItem{title: "没有匹配的场景", disabled: true})
		}
		i := menu(items)
		if i < 0 || i >= len(items) || items[i].title == "" || items[i].disabled {
			return sceneRow{}, nil
		}
		if !live() {
			break
		}
		if i >= start {
			return c.scenes[rows[i-start].ordinal-1], nil
		}
		switch i {
		case 1:
			if next := search(query); next != query {
				query, offset = next, 0
			}
		case 2:
			query, offset = "", 0
		case 3:
			reuse, offset = !reuse, 0
		case 4:
			offset -= switchPageSize
		case 5:
			offset += switchPageSize
		}
	}
	return sceneRow{}, errSwitchExpired
}
