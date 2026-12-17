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
