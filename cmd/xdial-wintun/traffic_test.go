package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestTrafficRates(t *testing.T) {
	var m trafficMeter
	start := time.Unix(100, 0)
	m.observe(start, trafficSample{"first", 100, 200})
	if d, u := m.rates(start); d != "—" || u != "—" || m.measured {
		t.Fatal("baseline counted")
	}
	now := start.Add(1500 * time.Millisecond)
	m.observe(now, trafficSample{"first", 1636, 203})
	if d, u := m.rates(now); d != "1.0 KiB/s" || u != "2.0 B/s" || m.down != 1536 || m.up != 3 || m.partial {
		t.Fatal(d, u, m)
	}
	if d, u := m.rates(now.Add(4 * time.Second)); d != "—" || u != "—" {
		t.Fatal("stale rate")
	}
	m.observe(now.Add(time.Second), m.last)
	if d, u := m.rates(m.at); d != "0.0 B/s" || u != d || !strings.Contains(m.totals(), "↓ 1.5 KiB    ↑ 3.0 B") {
		t.Fatal(d, u, m)
	}
	if trafficSize(1<<30) != "1.0 GiB" || trafficSize(math.MaxUint64) != "16.0 EiB" {
		t.Fatal("unit conversion")
	}
}

func TestTrafficDiscontinuity(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    trafficSample
		dt   time.Duration
	}{
		{"missing", trafficSample{}, time.Second}, {"replacement", trafficSample{"second", 900, 900}, time.Second},
		{"down reset", trafficSample{"first", 0, 700}, time.Second}, {"up reset", trafficSample{"first", 700, 0}, time.Second},
		{"sleep", trafficSample{"first", 600, 600}, time.Minute}, {"duplicate time", trafficSample{"first", 600, 600}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var m trafficMeter
			start := time.Unix(100, 0)
			m.observe(start, trafficSample{"first", 100, 200})
			m.observe(start.Add(time.Second), trafficSample{"first", 110, 220})
			now := m.at.Add(tc.dt)
			m.observe(now, tc.s)
			if m.live || m.down != 10 || m.up != 20 || !strings.Contains(m.totals(), "部分累计") {
				t.Fatal(m)
			}
			if tc.s.id != "first" {
				m.observe(now.Add(time.Second), trafficSample{"second", 999, 999})
				now = now.Add(2 * time.Second)
				m.observe(now, trafficSample{"first", 600, 600})
				if m.live || m.down != 10 || m.up != 20 {
					t.Fatal("gap counted")
				}
			}
			m.observe(now.Add(time.Second), trafficSample{"first", m.last.down + 7, m.last.up + 9})
			if !m.live || m.down != 17 || m.up != 29 || !m.partial {
				t.Fatal(m)
			}
		})
	}
}

func TestTrafficOverflow(t *testing.T) {
	var m trafficMeter
	start := time.Unix(100, 0)
	for i, s := range []trafficSample{{"a", 0, 0}, {"a", math.MaxUint64, 8}, {"a", 0, 0}, {"a", 1, 1}} {
		m.observe(start.Add(time.Duration(i)*time.Second), s)
	}
	if m.live || m.down != math.MaxUint64 || m.up != 8 {
		t.Fatal(m)
	}
}

func TestTrafficPanel(t *testing.T) {
	now := time.Unix(100, 0)
	var m trafficMeter
	m.observe(now.Add(-time.Second), trafficSample{"first", 0, 0})
	m.observe(now, trafficSample{"first", 1024, 2 << 20})
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		w, h := int(panelWidth*scale), int(panelHeight*scale)
		s := surface{w: w, h: h, scale: scale, pix: make([]uint32, w*h)}
		for _, tc := range []struct {
			phase trayPhase
			meter *trafficMeter
			show  bool
		}{{trayOnline, &m, true}, {trayIdle, &m, false}, {trayOnline, nil, false}} {
			labels := s.panel(tc.phase, "title", "hint", "target", "setup", tc.meter, now)
			found := 0
			for _, l := range labels {
				if l.label == "1.0 KiB/s" || l.label == "2.0 MiB/s" {
					found++
					if l.x+l.w >= 202 || l.y+l.h > 207 {
						t.Fatal("dial overlap")
					}
				}
				if l.label == m.totals() {
					found++
				}
			}
			if tc.show && found != 3 || !tc.show && found != 0 {
				t.Fatal("live/preview mismatch", found)
			}
		}
	}
}
