package main

import (
	"fmt"
	"strings"
	"time"
)

type homePanel struct {
	packet                              bool
	expanded, details, internet, routed bool
	alias                               string
	lastSample                          time.Time
	offset                              int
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
		h += 96
	}
	return h
}
func (c catalog) homeSummary(sc sceneRow) string {
	if sc.bindings == 0 && sc.defaultID == "direct" {
		return "全部直连，不经过 VPN"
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
	if len(names) == 0 {
		return "其他流量走" + final
	}
	label := strings.Join(names[:min(2, len(names))], "、")
	if len(names) > 2 {
		label += fmt.Sprintf("等 %d 项", len(names))
	}
	return label + "，其余走" + final
}
func (p homePanel) reach(phase trayPhase) string {
	if phase != trayOnline {
		return "未接入 VPN"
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
	const ink = 0x18252b
	const soft = 0x536b76
	const accent = 0x385e6d
	text := func(x, y, w, h, size, weight int, color uint32, t string) {
		labels = append(labels, panelText{x, y, w, h, size, weight, color, t})
	}
	h := p.height(c)
	s.round(0, 209, 360, float64(h-209), 0, solid(0xf0f3f4))
	s.round(16, 50, 328, 157, 22, func(x, y float64) uint32 { return blend(0x275f65, 0x142935, (x-16+y*.3)/383) })
	s.dial(v.phase == trayOnline)
	if v.phase == trayStarting || v.phase == trayStopping {
		s.arc(264, 129, 61, -90, 30, 2.5, 0xf5d599)
	}
	if v.phase == trayOnline {
		s.round(88, 13, 84, 24, 12, solid(0xdde7e2))
		text(98, 13, 72, 24, 13, 650, 0x37634d, hint)
		hint = "点按拨盘断开"
		if p.internet && !p.routed {
			hint = "仅内网 · 网关限制"
		}
	}
	text(32, 96, 166, 36, 23, 700, 0xffffff, title)
	text(32, 133, 166, 28, 13, 400, 0xe0eeef, hint)
	text(17, 212, 118, 35, 15, 700, ink, "上网方式")
	text(259, 212, 40, 35, 13, 500, ink, "自动")
	fill, knob := uint32(0xc7ced1), float64(312)
	if c.automatic {
		fill, knob = accent, 332
	}
	s.round(301, 219, 42, 21, 11, solid(fill))
	s.circle(knob, 229.5, 8.4, 0xffffff)
	arrow := func(x, y float64, opened bool) {
		d := 3.
		if opened {
			d = -3
		}
		s.line(x-4, y-d/2, x, y+d/2, 1.6, soft)
		s.line(x, y+d/2, x+4, y-d/2, 1.6, soft)
	}
	card := func(y, height int, name, detail string, active, user bool) {
		yy := float64(y)
		hh := float64(height)
		border := uint32(0xd9e0e3)
		if active {
			border = accent
		}
		s.round(16, yy, 328, hh, 15, solid(border))
		s.round(17.3, yy+1.3, 325.4, hh-2.6, 14, func(x, y float64) uint32 { return blend(0xffffff, 0xf6f8f9, (y-yy)/hh) })
		cy := yy + hh/2
		s.circle(44, cy, 16, 0xe4ecee)
		if user {
			s.circle(44, cy, 10, accent)
			s.circle(44, cy-3, 3.3, 0xffffff)
			s.round(38, cy+2, 12, 5, 2.5, solid(0xffffff))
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
			s.line(318, cy, 321, cy+3, 1.5, 0xffffff)
			s.line(321, cy+3, 326, cy-3, 1.5, 0xffffff)
		}
	}
	sc := c.scene(c.active)
	if status == "" {
		status = c.homeSummary(sc)
	}
	card(249, 60, sc.name, status, false, false)
	arrow(321, 279, p.expanded)
	for i := 0; i < p.rows(c); i++ {
		row := c.scenes[(i+p.offset)%len(c.scenes)]
		card(317+i*55, 51, row.name, c.homeSummary(row), row.id == sc.id, false)
	}
	y := p.accountY(c)
	text(17, y-35, 118, 34, 15, 700, ink, "账号")
	card(y, 58, account, sub, false, true)
	s.line(319, float64(y+25), 323, float64(y+29), 1.6, soft)
	s.line(323, float64(y+29), 319, float64(y+33), 1.6, soft)
	y += 68
	s.line(0, float64(y), 360, float64(y), 1, 0xdbe1e4)
	s.round(66, float64(y+8), 228, 28, 14, solid(0xe6ebed))
	down, up := m.rates(now)
	if v.phase != trayOnline {
		down, up = "0 B/s", "0 B/s"
	}
	text(80, y+7, 104, 30, 13, 500, soft, "↓ "+down)
	text(192, y+7, 104, 30, 13, 500, soft, "↑ "+up)
	s.line(180, float64(y+14), 180, float64(y+30), 1, 0xc9d2d6)
	arrow(324, float64(y+22), p.details)
	if p.details {
		text(20, y+47, 320, 26, 13, 650, accent, p.reach(v.phase))
		text(20, y+75, 320, 24, 12, 400, soft, m.totals())
		text(20, y+102, 320, 22, 12, 500, soft, "场景配置  ·  "+c.homeSummary(sc))
	}
	return labels
}
