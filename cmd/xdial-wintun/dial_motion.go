package main

import (
	"math"
	"time"
)

// Match the Mac wheel. The hub and finger stop stay fixed during motion.
type dialMotion struct {
	last                            time.Time
	angle, light, elapsed, previous float64
	step, stage, hole               int
	working, down, moved            bool
	x, y                            int
}

func holeAngle(i int) float64  { return -60 - 44*float64(i) }
func holeTravel(i int) float64 { return 25 - holeAngle(i) }
func holePoint(i int, rotation float64) (float64, float64) {
	a := (holeAngle(i) + rotation) * math.Pi / 180
	return 264 + 38*math.Cos(a), 129 + 38*math.Sin(a)
}
func (m *dialMotion) press(x, y int) {
	m.down = true
	m.x, m.y = x, y
	m.moved = false
	m.hole = -1
	m.previous = math.Atan2(float64(y-129), float64(x-264))
	for i := 0; i < 6; i++ {
		a, b := holePoint(i, m.angle)
		if math.Hypot(a-float64(x), b-float64(y)) <= 14 {
			m.hole = i
			break
		}
	}
}
func (m *dialMotion) move(x, y int) {
	if !m.down {
		return
	}
	if !m.moved && math.Hypot(float64(x-m.x), float64(y-m.y)) < 8 {
		return
	}
	m.moved = true
	if m.hole < 0 {
		return
	}
	a := math.Atan2(float64(y-129), float64(x-264))
	delta := math.Remainder(a-m.previous, 2*math.Pi) * 180 / math.Pi
	m.previous = a
	m.angle = max(0, min(holeTravel(m.hole), m.angle+delta))
}
func (m *dialMotion) release() bool {
	click := m.down && !m.moved
	m.down = false
	m.moved = false
	m.hole = -1
	return click
}
func (m *dialMotion) tick(now time.Time, phase trayPhase, reduced bool) bool {
	work := phase == trayStarting || phase == trayStopping
	target := 0.
	if phase == trayOnline {
		target = 1
	}
	dt := min(.08, max(0., now.Sub(m.last).Seconds()))
	if m.last.IsZero() {
		dt = 0
		m.hole = -1
		m.light = target
	}
	m.last = now
	if work != m.working {
		m.working = work
		m.release()
		m.step, m.stage, m.elapsed = 0, 0, 0
		if m.angle > 0 {
			m.stage = 3
		}
	}
	if reduced {
		m.light = target
		m.angle = 0
		return false
	}
	m.light += max(-dt/.45, min(dt/.45, target-m.light))
	if work {
		m.elapsed += dt
		switch m.stage {
		case 0:
			if m.elapsed >= .16 {
				m.hole = [...]int{1, 0, 3, 2, 0, 4}[m.step%6]
				m.step++
				m.stage = 1
				m.elapsed = 0
			}
		case 1:
			limit := holeTravel(m.hole)
			t := min(1, m.elapsed/(.22+limit/520))
			m.angle = limit * t * t * (3 - 2*t)
			if t == 1 {
				m.stage = 2
				m.elapsed = 0
			}
		case 2:
			if m.elapsed >= .1 {
				m.stage = 3
				m.hole = -1
			}
		case 3:
			m.angle = max(0, m.angle-330*dt)
			if m.angle == 0 {
				m.stage = 0
				m.elapsed = 0
			}
		}
	} else if !m.down {
		m.angle = max(0, m.angle-330*dt)
	}
	return work || m.angle > 0 || m.light != target
}

// The ring and holes use the Mac dark-surface accent and success tints.
// Keep the glow inside the rounded header, including at fractional DPI.
func dialBackdrop(x, y float64, m dialMotion) uint32 {
	t := m.light * m.light * (3 - 2*m.light)
	base := headerSurface((x - 16 + (y-50)*.36) / 384)
	glow := .10 + .20*t
	if m.working {
		glow = .20
	}
	d := (x-264)*(x-264) + (y-129)*(y-129)
	return blend(base, blend(0xa2b3bc, 0x91ad98, t), glow*math.Exp(-d/4300))
}

// rotary draws the dial. tint is the lit color: heroSuccess when connected,
// heroWarning or heroDanger while in-use lines keep failing, like the Mac
// DialControl connectedTint.
func (s *surface) rotary(m dialMotion, tint uint32) {
	t := m.light * m.light * (3 - 2*m.light)
	const white = 0xffffff
	success := tint
	const accent = 0xa2b3bc
	ring := blend(0x657780, success, t)
	// Evaluate coverage against the circle rather than a polygon. Fade the
	// moving highlight along the same track so it never leaves a seam.
	angle := float64(m.last.UnixMilli()%1600) * 360 / 1600
	s.shape(201, 66, 126, 126, func(x, y float64) float64 {
		return math.Abs(math.Hypot(x-264, y-129)-61) - 1.15
	}, func(x, y float64) uint32 {
		if !m.working {
			return ring
		}
		offset := math.Mod(math.Atan2(y-129, x-264)*180/math.Pi-angle+720, 360)
		if offset >= 96 {
			return ring
		}
		return blend(ring, accent, min(offset/86, (96-offset)/10))
	})
	disc := blend(0x41555f, blend(tint, 0, .075), t)
	s.circle(264, 129, 55, blend(0x71828a, blend(tint, white, .3), t))
	s.round(210, 75, 108, 108, 54, func(x, y float64) uint32 { return blend(disc, white, .095*(1-(y-75)/108)) })
	for i := 0; i < 6; i++ {
		x, y := holePoint(i, m.angle)
		pressed := i == m.hole && (m.down || m.working)
		dark, lit := uint32(0x30424b), uint32(0xf9fbfa)
		if pressed {
			dark = accent
			lit = blend(lit, success, .55)
		}
		if t > 0 {
			s.round(x-14, y-14, 28, 28, 14, func(a, b float64) uint32 {
				d := max(0., math.Hypot(a-x, b-y)-8.6)
				return blend(blend(disc, white, .095*(1-(b-75)/108)), white, .24*t*math.Exp(-d*d/10))
			})
		}
		s.round(x-8.6, y-8.6, 17.2, 17.2, 8.6, func(_, b float64) uint32 { return blend(blend(dark, 0x111d24, .28*max(0., 1-(b-y+8.6)/4)), lit, t) })
	}
	s.circle(264, 129, 18.5, blend(disc, white, .32+.18*t))
	s.circle(264, 129, 17.3, blend(disc, white, .09))
	s.arc(264, 129, 7, -45, 225, 1.9, white)
	s.line(264, 121, 264, 128, 1.9, white)
	s.line(286.4, 154.1, 294.2, 163.2, 10, blend(0xa2b0b7, 0xf3f7f5, t))
}
