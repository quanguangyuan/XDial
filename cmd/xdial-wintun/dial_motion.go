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
func (s *surface) rotary(m dialMotion) {
	t := m.light * m.light * (3 - 2*m.light)
	ring := blend(0x60757c, 0xa6c39d, t)
	disc := blend(0x4b626b, 0x92ae90, t)
	s.arc(264, 129, 61, 0, 360, 1.7, ring)
	if m.working {
		a := float64(m.last.UnixMilli()%1600) * 360 / 1600
		s.arc(264, 129, 61, a, a+86, 2.3, 0xf4d596)
	}
	s.circle(264, 129, 54, disc)
	for i := 0; i < 6; i++ {
		x, y := holePoint(i, m.angle)
		color := blend(0x304752, 0xfffce5, t)
		if i == m.hole && (m.down || m.working) {
			color = 0xf9e5b3
		}
		if t > 0 {
			s.circle(x, y, 11, blend(disc, 0xb5c699, t))
		}
		s.circle(x, y, 8.6, color)
	}
	s.circle(264, 129, 18.5, blend(0x8c9ca0, 0xcddbb8, t))
	s.circle(264, 129, 17.5, blend(0x60757d, 0x78967a, t))
	s.arc(264, 129, 7, -45, 225, 1.9, 0xf7faf9)
	s.line(264, 121, 264, 128, 1.9, 0xf7faf9)
	s.line(286.4, 154.1, 294.2, 163.2, 10, blend(0x93a2a7, 0xf4f8f5, t))
}
