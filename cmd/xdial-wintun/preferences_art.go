package main

import "math"

type prefsSymbol uint8

const (
	symbolLine prefsSymbol = iota
	symbolGroup
	symbolRule
	symbolScene
	symbolLibrary
	symbolSource
	symbolMapping
	symbolAuto
	symbolPreview
	symbolSearch
	symbolAdd
	symbolMore
	symbolClear
	symbolDirect
	symbolLock
	symbolCheck
	symbolNext
	symbolDown
	symbolPower
	symbolAppearance
	symbolShield
	symbolInfo
	symbolCopy
	symbolTrash
	symbolWifi     // Wi-Fi names on the 场景 cards
	symbolHandle   // ≡ reorder handle
	symbolMinus    // ⊖ remove a binding
	symbolAddRound // ⊕ add a Wi-Fi name
	symbolUpDown   // the chevron of a line picker
)

// Center an isotropic 20-unit drawing in a potentially non-square control.
// Dialog units have different horizontal and vertical scales.
func panelTile(w, h int, bg uint32) surface {
	s := surface{w: w, h: h, scale: 1, pix: make([]uint32, w*h)}
	for i := range s.pix {
		s.pix[i] = bg
	}
	return s
}
func (s surface) symbol(icon prefsSymbol, x, y, size float64, ink, bg uint32) {
	s.scale = size / 20
	s.ox = -x / s.scale
	s.oy = -y / s.scale
	const stroke = 1.65
	path := func(p ...float64) {
		for i := 2; i < len(p); i += 2 {
			s.line(p[i-2], p[i-1], p[i], p[i+1], stroke, ink)
		}
	}
	ring := func(x, y, r float64) { s.circle(x, y, r, ink); s.circle(x, y, r-stroke, bg) }
	box := func(x, y, w, h, r float64) {
		s.round(x, y, w, h, r, solid(ink))
		s.round(x+1.5, y+1.5, w-3, h-3, r-1, solid(bg))
	}
	switch icon {
	case symbolLine:
		path(5, 15, 5, 11, 15, 9, 15, 5)
		ring(5, 15, 3.4)
		ring(15, 5, 3.4)
	case symbolGroup:
		path(3, 10, 10, 14, 17, 10)
		path(3, 14, 10, 18, 17, 14)
		path(2, 6, 10, 2, 18, 6, 10, 10, 2, 6)
	case symbolRule:
		for _, y := range []float64{4, 10, 16} {
			path(8, y, 17, y)
			s.circle(3.5, y, 1.45, ink)
		}
	case symbolScene:
		for _, a := range []float64{2, 11} {
			for _, b := range []float64{2, 11} {
				box(a, b, 7, 7, 2)
			}
		}
	case symbolLibrary:
		path(3, 3, 3, 17)
		path(7, 3, 7, 17)
		path(11, 4, 16, 17)
		path(12, 3, 17, 16)
	case symbolSource:
		path(2, 6, 2, 16, 18, 16, 18, 6, 10, 6, 8, 3, 2, 3, 2, 6)
		path(3, 8, 17, 8)
	case symbolMapping:
		path(3, 6, 17, 6, 13, 2)
		path(17, 14, 3, 14, 7, 18)
	case symbolAuto:
		path(3, 6, 17, 6)
		path(3, 14, 17, 14)
		ring(7, 6, 3)
		ring(13, 14, 3)
	case symbolPower:
		ring(10, 11, 7)
		s.circle(10, 4, 3.2, bg)
		path(10, 2, 10, 10)
	case symbolAppearance:
		ring(10, 10, 7.5)
		for y := 3.5; y <= 16.5; y += .5 {
			path(10, y, 10+math.Sqrt(max(0, 42.25-(y-10)*(y-10))), y)
		}
	case symbolShield:
		path(10, 2, 17, 5, 17, 10, 10, 18, 3, 10, 3, 5, 10, 2)
		path(7, 10, 9.5, 12.5, 13.5, 7.5)
	case symbolInfo:
		ring(10, 10, 7.5)
		s.circle(10, 6.5, 1.2, ink)
		path(10, 9, 10, 14.5)
	case symbolPreview:
		box(2, 3, 16, 12, 2.5)
		path(7, 18, 13, 18)
		path(10, 15, 10, 18)
		path(5, 10, 8, 7, 11, 10, 15, 7)
	case symbolSearch:
		ring(8.5, 8.5, 6.4)
		path(13, 13, 17.5, 17.5)
	case symbolAdd:
		path(3, 10, 17, 10)
		path(10, 3, 10, 17)
	case symbolMore:
		for _, x := range []float64{4, 10, 16} {
			s.circle(x, 10, 1.55, ink)
		}
	case symbolClear:
		path(5, 5, 15, 15)
		path(15, 5, 5, 15)
	case symbolDirect:
		path(3, 15, 16, 4)
		path(6, 4, 16, 4, 16, 14)
	case symbolLock:
		ring(10, 7, 4.8)
		box(3, 7, 14, 11, 2.5)
		path(10, 11, 10, 14)
	case symbolCheck:
		path(3, 10, 8, 15, 17, 5)
	case symbolNext:
		path(7, 4, 13, 10, 7, 16)
	case symbolDown:
		path(4, 7, 10, 13, 16, 7)
	case symbolCopy:
		box(7, 2, 11, 12, 2.5)
		box(2, 6, 11, 12, 2.5)
	case symbolTrash:
		path(3, 5, 17, 5)
		path(8, 5, 8, 3, 12, 3, 12, 5)
		path(5, 5, 6, 17.5, 14, 17.5, 15, 5)
		path(8.5, 8.5, 8.5, 14.5)
		path(11.5, 8.5, 11.5, 14.5)
	case symbolWifi:
		for _, r := range []float64{4.5, 8.5, 12.5} {
			s.arc(10, 16.5, r, 225, 315, stroke, ink)
		}
		s.circle(10, 16.5, 1.6, ink)
	case symbolHandle:
		for _, y := range []float64{6, 10, 14} {
			path(4, y, 16, y)
		}
	case symbolMinus:
		ring(10, 10, 7.5)
		path(6.5, 10, 13.5, 10)
	case symbolAddRound:
		s.circle(10, 10, 8, ink)
		s.line(6, 10, 14, 10, 1.8, bg)
		s.line(10, 6, 10, 14, 1.8, bg)
	case symbolUpDown:
		path(6, 8, 10, 4, 14, 8)
		path(6, 12, 10, 16, 14, 12)
	}
}

func (s surface) panelBox(radius, stroke float64, fill, edge uint32) {
	s.panelRows(radius, stroke, edge, func(float64) uint32 { return fill })
}

// Sample once per scanline so a tray-style gradient costs no per-pixel blends
// beyond the antialiased edges. Native edits retain a flat interior.
func (s surface) panelRows(radius, stroke float64, edge uint32, shade func(float64) uint32) {
	w, h := float64(s.w), float64(s.h)
	r := min(radius, w/2, h/2)
	for y := 0; y < s.h; y++ {
		fill := shade((float64(y) + .5) / h)
		dy := math.Abs(float64(y)+.5-h/2) - h/2 + r
		for x := 0; x < s.w; x++ {
			i := y*s.w + x
			dx := math.Abs(float64(x)+.5-w/2) - w/2 + r
			d := max(dx, dy) - r
			if dx > 0 && dy > 0 {
				d = math.Hypot(dx, dy) - r
			}
			if d+stroke <= -0.5 {
				s.pix[i] = fill
				continue
			}
			s.pix[i] = blend(s.pix[i], blend(edge, fill, .5-d-stroke), .5-d)
		}
	}
}

// cardSegment paints one listbox item of a card spanning several items.
// Only the first item shows the top edge and only the last the bottom edge.
func (s surface) cardSegment(radius, stroke float64, fill, edge uint32, top, bottom bool) {
	w := float64(s.w)
	ext := radius + stroke + 2
	y0, h := 0., float64(s.h)
	if !top {
		y0, h = -ext, h+ext
	}
	if !bottom {
		h += ext
	}
	r := min(radius, w/2, h/2)
	for y := 0; y < s.h; y++ {
		dy := math.Abs(float64(y)+.5-y0-h/2) - h/2 + r
		for x := 0; x < s.w; x++ {
			i := y*s.w + x
			dx := math.Abs(float64(x)+.5-w/2) - w/2 + r
			d := max(dx, dy) - r
			if dx > 0 && dy > 0 {
				d = math.Hypot(dx, dy) - r
			}
			if d+stroke <= -0.5 {
				s.pix[i] = fill
				continue
			}
			s.pix[i] = blend(s.pix[i], blend(edge, fill, .5-d-stroke), .5-d)
		}
	}
}

// toggleArt paints a compact 36×20 switch with its left edge at x.
func (s *surface) toggleArt(x, cy, u float64, on, enabled bool, fill uint32) {
	track := panelSwitchOff
	if on {
		track = panelAccent
	}
	if !enabled {
		track = blend(track, fill, .55)
	}
	s.round(x, cy-10*u, 36*u, 20*u, 10*u, solid(track))
	knob := x + 10*u
	if on {
		knob += 16 * u
	}
	s.circle(knob, cy, 8*u, knobColor(on))
}

// accountMark is the app mark on its own dark tile, so it keeps the light
// palette's slate accent in both appearances.
func (s surface) accountMark() {
	size := float64(min(s.w, s.h))
	s.scale = size / 40
	s.ox = (size - float64(s.w)) / (2 * s.scale)
	s.oy = (size - float64(s.h)) / (2 * s.scale)
	s.round(0, 0, 40, 40, 11, func(x, y float64) uint32 { return headerSurface((x + y) / 80) })
	s.circle(20, 20, 13, 0xc5d9d9)
	s.circle(20, 20, 11.7, lightPalette.Accent)
	for i := 0; i < 6; i++ {
		x, y := holePoint(i, 0)
		s.circle(20+(x-264)*.215, 20+(y-129)*.215, 1.95, 0xffffff)
	}
	s.circle(20, 20, 3.7, 0xffffff)
	s.circle(20, 20, 2.4, lightPalette.Accent)
	s.line(26, 26, 28, 28, 2.4, 0xffffff)
}

func (s surface) cardArt(page settingsPage, v settingsSummary, selected, focus, hover bool, u float64) {
	fill, edge, stroke := panelCard, panelEdge, 1.
	if hover {
		fill = panelHover
		edge = panelHoverEdge
	}
	if selected {
		fill = panelSelection
		edge = panelSelectionEdge
	}
	if focus {
		stroke, edge = 2, panelAccent
	}
	if !selected && !hover {
		s.panelRows(9*u, stroke, edge, cardSurface)
	} else {
		s.panelBox(9*u, stroke, fill, edge)
	}
	symbol := prefsSymbol(page)
	tint := panelAccent
	if page == settingsLines {
		if v.detail == "直连" {
			symbol = symbolDirect
			tint = panelMuted
		} else if v.detail == "AnyConnect" {
			symbol = symbolLock
		}
	}
	if page == settingsScenes && v.active {
		symbol = symbolCheck
	}
	chip := panelChip
	if selected {
		chip = panelCard
	}
	y := float64(s.h) / 2
	if !v.plain {
		s.circle(24*u, y, 14*u, chip)
		if v.glyph == 0 {
			s.symbol(symbol, 15*u, y-9*u, 18*u, tint, chip)
		}
	}
	if v.canToggle {
		h := float64(s.h)
		w := float64(s.w)
		track := panelSwitchOff
		if v.active {
			track = panelAccent
		}
		if v.dim {
			track = blend(track, fill, .55)
		}
		x := w - 49*u
		s.round(x, h/2-10*u, 36*u, 20*u, 10*u, solid(track))
		knob := x + 10*u
		if v.active {
			knob += 16 * u
		}
		s.circle(knob, h/2, 8*u, knobColor(v.active))
	} else if !v.plain || v.action {
		s.symbol(symbolNext, float64(s.w)-26*u, y-7*u, 14*u, panelMuted, fill)
	}
}

// Draw the byte percentage below the label, including the empty track at 0%.
func (s surface) updateProgress(percent int, u float64) {
	w := float64(s.w) - 32*u
	if w <= 0 {
		return
	}
	y := float64(s.h) - 12*u
	s.round(16*u, y, w, 5*u, 2.5*u, solid(panelEdge))
	if percent > 0 {
		filled := w * float64(min(percent, 100)) / 100
		s.round(16*u, y, filled, 5*u, min(filled/2, 2.5*u), solid(panelAccent))
	}
}
