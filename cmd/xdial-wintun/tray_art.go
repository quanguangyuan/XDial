package main

import (
	"math"
	"time"
)

// Flat dial geometry follows the desktop popover. Coordinates are in DIPs.
type surface struct {
	w, h          int
	ox, oy, scale float64
	pix           []uint32
	dc            uintptr
}

func blend(a, b uint32, t float64) uint32 {
	if t >= 1 {
		return b
	}
	if t <= 0 {
		return a
	}
	var n uint32
	for _, k := range []uint{0, 8, 16} {
		n |= uint32(float64((a>>k)&255)*(1-t)+float64((b>>k)&255)*t+.5) << k
	}
	return n
}
func (s *surface) shape(x, y, w, h float64, dist func(float64, float64) float64, fill func(float64, float64) uint32) {
	loX := max(0, int(math.Floor((x-s.ox)*s.scale))-1)
	loY := max(0, int(math.Floor((y-s.oy)*s.scale))-1)
	endX := min(s.w, int(math.Ceil((x+w-s.ox)*s.scale))+1)
	endY := min(s.h, int(math.Ceil((y+h-s.oy)*s.scale))+1)
	for j := loY; j < endY; j++ {
		py := s.oy + (float64(j)+.5)/s.scale
		for i := loX; i < endX; i++ {
			px := s.ox + (float64(i)+.5)/s.scale
			t := .5 - dist(px, py)*s.scale
			if t > 0 {
				idx := j*s.w + i
				s.pix[idx] = blend(s.pix[idx], fill(px, py), t)
			}
		}
	}
}
func solid(c uint32) func(float64, float64) uint32 { return func(float64, float64) uint32 { return c } }
func (s *surface) round(x, y, w, h, r float64, c func(float64, float64) uint32) {
	s.shape(x, y, w, h, func(a, b float64) float64 {
		dx := math.Abs(a-x-w/2) - w/2 + r
		dy := math.Abs(b-y-h/2) - h/2 + r
		return math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - r
	}, c)
}
func (s *surface) circle(x, y, r float64, c uint32) {
	s.shape(x-r, y-r, 2*r, 2*r, func(a, b float64) float64 { return math.Hypot(a-x, b-y) - r }, solid(c))
}
func (s *surface) line(x, y, ex, ey, sw float64, c uint32) {
	dx, dy := ex-x, ey-y
	rad := sw / 2
	s.shape(min(x, ex)-rad, min(y, ey)-rad, math.Abs(dx)+sw, math.Abs(dy)+sw, func(a, b float64) float64 {
		t := max(0, min(1, ((a-x)*dx+(b-y)*dy)/(dx*dx+dy*dy)))
		return math.Hypot(a-x-dx*t, b-y-dy*t) - rad
	}, solid(c))
}
func (s *surface) arc(x, y, r, start, end, sw float64, c uint32) {
	for deg := start; deg < end; deg += 10 {
		a, b := deg*math.Pi/180, min(end, deg+10)*math.Pi/180
		s.line(x+r*math.Cos(a), y+r*math.Sin(a), x+r*math.Cos(b), y+r*math.Sin(b), sw, c)
	}
}
func (s *surface) dial(on bool) {
	ring, disc, hole, hub, rim, stop := uint32(0x60757c), uint32(0x506670), uint32(0x354b55), uint32(0x60757d), uint32(0x8c9ca0), uint32(0x93a2a7)
	if on {
		ring, disc, hole, hub, rim, stop = 0x93afa2, 0x98b7a6, 0xf4f8f5, 0xa4bfaf, 0xcfdfd5, 0xf4f8f5
	}
	s.arc(264, 129, 61, 0, 360, 2, ring)
	s.circle(264, 129, 54, disc)
	for _, p := range [][2]float64{{283, 96.09}, {254.81, 92.13}, {231.77, 108.86}, {226.83, 136.90}, {242.75, 160.50}, {270.60, 166.42}} {
		s.circle(p[0], p[1], 8.6, hole)
	}
	s.circle(264, 129, 18.5, rim)
	s.circle(264, 129, 17.5, hub)
	s.arc(264, 129, 7, -45, 225, 1.9, 0xf7faf9)
	s.line(264, 121, 264, 128, 1.9, 0xf7faf9)
	s.line(286.4, 154.1, 294.2, 163.2, 10, stop)
}

const panelWidth = 360
const panelHeight = 490

type panelText struct {
	x, y, w, h, size, weight int
	color                    uint32
	label                    string
}

func (s *surface) panel(phase trayPhase, title, hint, target, link string, meter *trafficMeter, now time.Time) []panelText {
	for i := range s.pix {
		s.pix[i] = panelPaper
	}
	s.round(0, 0, 360, panelHeight, 17, solid(panelFrame))
	s.round(1, 1, 358, panelHeight-2, 16, solid(panelPaper))
	s.round(16, 50, 328, 157, 22, func(x, y float64) uint32 { return blend(0x285e62, 0x172d38, ((x-16)*328+(y-50)*110)/119684) })
	s.dial(phase == trayOnline)
	if phase == trayStarting || phase == trayStopping {
		s.arc(264, 129, 61, -90, 30, 2.5, 0xf5d599)
	}
	// Settings and overflow have separate hit targets.
	s.circle(289, 25, 14, panelToolRing)
	s.circle(289, 25, 13, panelCard)
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi / 4
		s.line(289+5*math.Cos(a), 25+5*math.Sin(a), 289+7*math.Cos(a), 25+7*math.Sin(a), 2.6, panelToolInk)
	}
	s.circle(289, 25, 5.8, panelToolInk)
	s.circle(289, 25, 2.5, panelCard)
	s.circle(327, 25, 14, panelToolRing)
	s.circle(327, 25, 13, panelCard)
	for _, x := range []float64{322, 327, 332} {
		s.circle(x, 25, 1.5, panelMuted)
	}
	for _, y := range []float64{247, 312, accountTop} {
		s.round(16, y, 328, 56, 15, solid(panelEdge))
		s.round(17, y+1, 326, 54, 14, solid(panelCard))
		s.circle(44, y+28, 16, panelChip)
		if y == 247 {
			for _, dx := range []float64{38, 46} {
				for _, dy := range []float64{22, 30} {
					s.round(dx, y+dy, 5, 5, 1.2, solid(panelToolInk))
				}
			}
		} else if y == accountTop {
			s.circle(44, y+28, 11, panelToolInk)
			s.circle(44, y+25, 3.5, panelOnAccent)
			s.round(38, y+30, 12, 5, 2.5, solid(panelOnAccent))
		} else {
			s.line(38, y+32, 44, y+24, 1.6, panelToolInk)
			s.line(44, y+24, 50, y+30, 1.6, panelToolInk)
			for _, p := range [][2]float64{{38, 32}, {44, 24}, {50, 30}} {
				s.circle(p[0], y+p[1], 2.5, panelToolInk)
			}
		}
		s.line(318, y+24, 322, y+28, 1.6, panelMuted)
		s.line(322, y+28, 318, y+32, 1.6, panelMuted)
	}
	color := uint32(0xbed3d8)
	if phase == trayOnline {
		color = 0x91dfbe
	} else if phase == trayFailed || phase == trayUnverified {
		color = 0xffb498
	}
	online := phase == trayOnline && meter != nil
	badgeY := 75
	if online {
		badgeY = 61
		link = meter.totals()
	}
	s.circle(37, float64(badgeY+11), 4, color)
	labels := []panelText{
		{18, 8, 75, 32, 22, 700, panelInk, "XDial"}, {88, 11, 179, 29, 13, 500, panelMuted, panelVersion()},
		{48, badgeY, 138, 22, 12, 500, 0xddebec, "单目标 VPN"},
		{18, 213, 140, 30, 14, 650, panelInk, "场景与线路"},
		{153, 213, 191, 30, 12, 400, panelMuted, target},
		{71, accountTop + 6, 231, 22, 15, 650, panelInk, "账号"},
		{71, accountTop + 28, 232, 22, 12, 400, panelMuted, "点击设置账号"},
		{18, 440, 324, 38, 13, 450, panelAccent, link},
	}
	if !online {
		return append(labels, panelText{32, 101, 167, 38, 24, 650, 0xffffff, title}, panelText{33, 139, 166, 26, 13, 400, 0xe2ecec, hint})
	}
	down, up := meter.rates(now)
	return append(labels,
		panelText{32, 83, 167, 33, 24, 650, 0xffffff, title},
		panelText{33, 116, 166, 22, 13, 400, 0xe2ecec, hint},
		panelText{33, 142, 34, 22, 12, 500, 0x91dfbe, "下载"},
		panelText{69, 142, 130, 22, 15, 600, 0xffffff, down},
		panelText{33, 165, 34, 22, 12, 500, 0xbed3d8, "上传"},
		panelText{69, 165, 130, 22, 15, 600, 0xffffff, up})
}
