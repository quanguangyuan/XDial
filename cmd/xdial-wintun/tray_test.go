package main

import (
	"testing"
	"time"
)

func TestTraySessionView(t *testing.T) {
	var v trayView
	now := time.Unix(1234, 0)
	v.ready(now)
	if v.phase != trayIdle || !v.start() || v.start() {
		t.Fatal("duplicate or unsolicited login")
	}
	if title, _ := v.labels(now); title != "连接中" {
		t.Fatal("premature success")
	}
	v.ready(now)
	v.ready(now.Add(time.Minute))
	if status, d := v.labels(now.Add(61 * time.Second)); status != "已连接" || d != "00:01:01" || v.start() {
		t.Fatal("ready or duration mismatch")
	}
	v.stopping()
	v.ready(now)
	if v.phase != trayStopping || v.start() {
		t.Fatal("late ready during stop")
	}
	v.finish(0)
	if v.phase != trayIdle || !v.start() {
		t.Fatal("stop not confirmed")
	}
	v.stopping()
	v.ready(now)
	v.finish(exitCancelled)
	if v.phase != trayIdle {
		t.Fatal("cancel")
	}
	for _, code := range []uint32{exitLost, exitRoute, exitPreflight, 1, 0} {
		v.start()
		v.finish(code)
		v.ready(now)
		if v.phase != trayFailed || v.detail == "" {
			t.Fatal("error masked", code)
		}
	}
	v.start()
	v.finish(exitCleanup)
	if v.start() || v.phase != trayUnverified {
		t.Fatal("reconnected after unverified cleanup")
	}
}

func TestTrayDial(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		w, h := int(panelWidth*scale), int(panelHeight*scale)
		s := surface{w: w, h: h, scale: scale, pix: make([]uint32, w*h)}
		for _, phase := range []trayPhase{trayIdle, trayOnline, trayStarting, trayStopping, trayFailed, trayUnverified} {
			title, hint := (trayView{phase: phase}).labels(time.Time{})
			labels := s.panel(phase, title, hint, "10.1.2.3/32", "test", nil, time.Time{})
			for _, v := range labels {
				if v.x < 0 || v.y < 0 || v.x+v.w > panelWidth || v.y+v.h > panelHeight {
					t.Fatal("label clipped")
				}
			}
			want := uint32(0x354b55)
			if phase == trayOnline {
				want = 0xf4f8f5
			}
			for _, p := range [][2]int{{283, 96}, {255, 92}, {232, 109}, {227, 137}, {243, 161}, {271, 166}} {
				if s.pix[int(scale*float64(p[1]))*w+int(scale*float64(p[0]))] != want {
					t.Fatal("missing finger hole or incorrect state")
				}
			}
		}
	}
}
