package main

import (
	"math"
	"testing"
	"time"
)

func TestRotaryDial(t *testing.T) {
	var m dialMotion
	now := time.Unix(100, 0)
	m.tick(now, trayIdle, false)
	step := func(p trayPhase, n int) {
		for i := 0; i < n; i++ {
			now = now.Add(20 * time.Millisecond)
			m.tick(now, p, false)
		}
	}
	step(trayStarting, 10)
	if m.hole != 1 || m.angle <= 0 {
		t.Fatal("pull")
	}
	step(trayStarting, 27)
	if math.Abs(m.angle-holeTravel(1)) > 0.01 {
		t.Fatal("stop", m.angle)
	}
	step(trayOnline, 28)
	if m.angle != 0 || m.light != 1 {
		t.Fatal("settle")
	}
	m.press(283, 96)
	m.move(301, 129)
	if m.angle < 50 || m.release() {
		t.Fatal("drag was click")
	}
	step(trayOnline, 15)
	if m.angle != 0 {
		t.Fatal("return")
	}
	m.press(264, 129)
	if !m.release() {
		t.Fatal("tap lost")
	}
	if m.tick(now, trayStopping, true) || m.angle != 0 {
		t.Fatal("reduced motion")
	}
}

func TestRotaryPalette(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 2} {
		size := int(160 * scale)
		s := surface{w: size, h: size, ox: 184, oy: 49, scale: scale, pix: make([]uint32, size*size)}
		for _, m := range []dialMotion{{}, {working: true, angle: 66, hole: 1}, {light: 1}} {
			s.rotary(m, heroSuccess)
			x, y := holePoint(1, m.angle)
			p := s.pix[int((y-s.oy)*scale)*size+int((x-s.ox)*scale)]
			if m.light == 1 && p != 0xf9fbfa || m.working && p != 0xa2b3bc || !m.working && m.light == 0 && p != 0x30424b {
				t.Fatalf("finger hole %06x", p)
			}
		}
	}
}
