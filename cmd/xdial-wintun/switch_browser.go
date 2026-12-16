package main

import "fmt"

// Keep the eligibility of each original F2 row, including unavailable scenes
// that can be compared but must never be committed. Scan the library once.
type switchBrowser struct {
	all         []memberChoice
	eligibility []error
	query       string
	reuse       bool
	offset      int
	reviewed    string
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

func (b *switchBrowser) choose(c catalog, live func() bool, menu func([]menuItem) int, search func(string) string) (sceneRow, error) {
	for live() {
		query, reuse, offset := b.query, b.reuse, b.offset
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
			label := r.label
			if r.id == b.reviewed {
				label = "刚查看 · " + label
			}
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s", r.ordinal, label), checked: r.id == c.active})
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
				b.query, b.offset = next, 0
			}
		case 2:
			b.query, b.offset = "", 0
		case 3:
			b.reuse, b.offset = !reuse, 0
		case 4:
			b.offset -= switchPageSize
		case 5:
			b.offset += switchPageSize
		}
	}
	return sceneRow{}, errSwitchExpired
}

type switchDecision uint8

const (
	switchCancel switchDecision = iota
	switchBack
	switchAccept
)

// Keep the browser only for this F2 invocation. A reviewed proposal never
// survives a return to the list, even if the next scene uses the same VPN.
func reviewOnlineScenes(c catalog, view trayView, preview bool, live func() bool, menu func([]menuItem) int, search func(string) string, review func(string, bool) switchDecision) (switchProposal, error) {
	b := c.switchBrowser(view)
	current := c.sceneCard(c.active)
	for {
		sc, err := b.choose(c, live, menu, search)
		if err != nil || sc.id == "" {
			return switchProposal{}, err
		}
		proposal, reason := c.proposeSwitch(view, sc.id)
		if reason == errSwitchExpired {
			return switchProposal{}, reason
		}
		detail := "当前　" + current.details() + "\n\n目标　" + c.sceneCard(sc.id).details() + "\n\n"
		selectable := reason == nil && (sc.id != c.active || c.automatic)
		switch {
		case reason != nil:
			detail += reason.Error()
		case !selectable:
			detail += "已选中此场景。"
		default:
			detail += "保留线路　" + current.vpn + "\n\n"
			if preview {
				detail += "仅更改内存示例，没有真实连接。"
			} else {
				detail += "仅保存场景选择，保留现有单目标隧道。不会重新登录或应用完整分流。"
			}
			if c.automatic {
				detail += "手动选择将关闭自动模式。"
			}
		}
		switch review(detail, selectable) {
		case switchBack:
			b.reviewed = sc.id
		case switchAccept:
			if !selectable {
				return switchProposal{}, nil
			}
			if !live() {
				return switchProposal{}, errSwitchExpired
			}
			return proposal, nil
		default:
			return switchProposal{}, nil
		}
	}
}
