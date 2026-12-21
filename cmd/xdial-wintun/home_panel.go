package main

import (
	"fmt"
	"strings"
	"time"
)

type homePanel struct {
	wheel                               dialMotion
	packet, proxy                       bool
	expanded, details, internet, routed bool
	alias                               string
	lastSample                          time.Time
	offset                              int
	// facts is the reviewed selection of the running dial, for 连接详情.
	facts connectionFacts
}

func (p homePanel) rows(c catalog) int {
	if !p.expanded {
		return 0
	}
	return min(4, len(c.scenes))
}
func (p homePanel) accountY(c catalog) int { return 346 + p.rows(c)*55 }
func (p homePanel) height(c catalog) int {
	h := p.accountY(c) + 112
	if p.details {
		h += detailsHeight
	}
	return h
}

// The expanded footer: reach, totals, scene summary and the 连接详情 link.
const detailsHeight = 124

// detailsLink is the footer row that opens 连接详情 while connected.
func (p homePanel) detailsLink(c catalog, y int) bool {
	top := p.accountY(c) + 68 + 122
	return p.details && y >= top && y < p.height(c)
}

func (c catalog) homeSummary(sc sceneRow) string {
	if !sc.routed {
		return "全部直连，无需连接"
	}
	var names []string
	for _, b := range c.mappings[sc.id].bindings {
		if b.line == sc.defaultID {
			continue
		}
		for _, r := range c.rules {
			if r.id == b.rule && r.enabled {
				names = append(names, r.name)
				break
			}
		}
	}
	final := c.line(sc.defaultID).name
	if final == "" {
		final = "默认线路"
	}
	final = uiText(final)
	if len(names) == 0 {
		return tr("其他流量走"+final, "Other traffic: "+final)
	}
	label := strings.Join(names[:min(2, len(names))], tr("、", ", "))
	if len(names) > 2 {
		label += tr(fmt.Sprintf("等 %d 项", len(names)), fmt.Sprintf(" and %d more", len(names)-2))
	}
	return label + tr("，其余走"+final, "; others: "+final)
}
func (p homePanel) reach(phase trayPhase) string {
	if phase != trayOnline {
		if p.proxy {
			return "未连接"
		}
		return "未接入 VPN"
	}
	if p.proxy {
		return "场景分流已启用 · 代理线路，未使用 VPN"
	}
	if p.packet {
		if !p.routed {
			return "场景分流已启用 · 仅接管私网 IPv4"
		}
		return "场景分流已启用 · 网关允许的 IPv4"
	}
	if !p.internet {
		return "私网走 VPN · 公网沿用系统网络"
	}
	if !p.routed {
		return "网关未开放公网路由 · 仅接入私网"
	}
	return "已接入网关允许的公网 IPv4 网段"
}
func (s *surface) homeView(p homePanel, c catalog, v trayView, title, hint, status, account, sub string, m trafficMeter, now time.Time) []panelText {
	// Reuse the dial and toolbar geometry, replace the old three-row body.
	base := s.panel(v.phase, title, hint, "", "", nil, now)
	labels := []panelText{base[0]}
	ink, soft, accent := panelInk, panelMuted, panelAccent
	text := func(x, y, w, h, size, weight int, color uint32, t string) {
		labels = append(labels, panelText{x, y, w, h, size, weight, color, t})
	}
	h := p.height(c)
	s.round(0, 209, 360, float64(h-209), 0, solid(panelPaper))
	s.round(16, 50, 328, 157, 22, func(x, y float64) uint32 { return dialBackdrop(x, y, p.wheel) })
	s.rotary(p.wheel)
	if v.phase == trayOnline {
		s.round(88, 13, 84, 24, 12, solid(panelBadge))
		text(98, 13, 72, 24, 13, 650, panelBadgeInk, hint)
		hint = "点按拨盘断开"
		if p.internet && !p.routed {
			hint = "仅内网 · 网关限制"
		}
	}
	text(32, 96, 166, 36, 23, 700, 0xffffff, title)
	text(32, 133, 166, 28, 13, 400, 0xe0eeef, hint)
	text(17, 212, 118, 35, 15, 700, ink, "上网方式")
	text(259, 212, 40, 35, 13, 500, ink, "自动")
	fill, knob := panelSwitchOff, float64(312)
	if c.automatic {
		fill, knob = accent, 332
	}
	s.round(301, 219, 42, 21, 11, solid(fill))
	s.circle(knob, 229.5, 8.4, knobColor(c.automatic))
	arrow := func(x, y float64, opened bool) {
		d := 3.
		if opened {
			d = -3
		}
		s.line(x-4, y-d/2, x, y+d/2, 1.6, soft)
		s.line(x, y+d/2, x+4, y-d/2, 1.6, soft)
	}
	card := func(y, height int, name, detail string, active, user bool, glyph rune) {
		yy := float64(y)
		hh := float64(height)
		border := panelEdge
		if active {
			border = accent
		}
		s.round(16, yy, 328, hh, 15, solid(border))
		s.round(17.3, yy+1.3, 325.4, hh-2.6, 14, func(x, y float64) uint32 { return cardSurface((y - yy) / hh) })
		cy := yy + hh/2
		s.circle(44, cy, 16, panelChip)
		if user {
			s.circle(44, cy, 10, accent)
			s.circle(44, cy-3, 3.3, panelOnAccent)
			s.round(38, cy+2, 12, 5, 2.5, solid(panelOnAccent))
		} else if glyph != 0 {
			// The scene's Mac catalog icon, drawn with the icon font.
			text(28, int(cy)-16, 32, 32, 16, 400, accent, string(glyph))
		} else {
			for _, x := range []float64{37, 45} {
				for _, d := range []float64{-7, 1} {
					s.round(x, cy+d, 6, 6, 1.5, solid(accent))
				}
			}
		}
		text(69, y+height/2-22, 238, 23, 14, 650, ink, name)
		text(69, y+height/2, 238, 21, 12, 400, soft, detail)
		if active {
			s.circle(322, cy, 8, accent)
			s.line(318, cy, 321, cy+3, 1.5, panelOnAccent)
			s.line(321, cy+3, 326, cy-3, 1.5, panelOnAccent)
		}
	}
	sc := c.scene(c.active)
	if status == "" {
		status = c.homeSummary(sc)
	}
	card(249, 60, sc.name, status, false, false, sc.sceneIcon().glyph)
	arrow(321, 279, p.expanded)
	for i := 0; i < p.rows(c); i++ {
		row := c.scenes[(i+p.offset)%len(c.scenes)]
		card(317+i*55, 51, row.name, c.homeSummary(row), row.id == sc.id, false, row.sceneIcon().glyph)
	}
	y := p.accountY(c)
	text(17, y-35, 118, 34, 15, 700, ink, "账号")
	card(y, 58, account, sub, false, true, 0)
	s.line(319, float64(y+25), 323, float64(y+29), 1.6, soft)
	s.line(323, float64(y+29), 319, float64(y+33), 1.6, soft)
	y += 68
	s.line(0, float64(y), 360, float64(y), 1, panelSeparator)
	s.round(66, float64(y+8), 228, 28, 14, solid(panelRail))
	down, up := m.rates(now)
	if v.phase != trayOnline {
		down, up = "0 B/s", "0 B/s"
	}
	text(80, y+7, 104, 30, 13, 500, soft, "↓ "+down)
	text(192, y+7, 104, 30, 13, 500, soft, "↑ "+up)
	s.line(180, float64(y+14), 180, float64(y+30), 1, panelDivider)
	arrow(324, float64(y+22), p.details)
	if p.details {
		text(20, y+47, 320, 26, 13, 650, accent, p.reach(v.phase))
		text(20, y+75, 320, 24, 12, 400, soft, m.totals())
		text(20, y+102, 320, 22, 12, 500, soft, "场景配置  ·  "+c.homeSummary(sc))
		if v.phase == trayOnline {
			text(20, y+128, 320, 22, 12, 650, accent, "连接详情 ›")
		}
	}
	return labels
}
