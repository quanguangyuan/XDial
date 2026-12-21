package main

import (
	"fmt"
	"math"
	"time"
)

const maxTrafficGap = 3 * time.Second

type trafficSample struct {
	id       string
	down, up uint64
}

// Owned by the tray window thread. A new dial gets a new meter, even if
// Windows recycles an interface index. Only consecutive samples contribute.
type trafficMeter struct {
	last                    trafficSample
	at                      time.Time
	down, up                uint64
	downRate, upRate        float64
	measured, partial, live bool
}

func (m *trafficMeter) observe(now time.Time, s trafficSample) {
	m.live = false
	if s.id == "" || (m.last.id != "" && m.last.id != s.id) {
		m.at = time.Time{}
		m.partial = true
		return
	}
	prev, at := m.last, m.at
	m.last, m.at = s, now
	if at.IsZero() {
		return
	}
	dt := now.Sub(at)
	if dt <= 0 || dt > maxTrafficGap || s.down < prev.down || s.up < prev.up {
		m.partial = true
		return
	}
	d, u := s.down-prev.down, s.up-prev.up
	if math.MaxUint64-m.down < d || math.MaxUint64-m.up < u {
		m.partial = true
		return
	}
	m.down += d
	m.up += u
	m.downRate, m.upRate = float64(d)/dt.Seconds(), float64(u)/dt.Seconds()
	m.live, m.measured = true, true
}

func trafficSize(v float64) string {
	units := [...]string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func (m trafficMeter) rates(now time.Time) (string, string) {
	if !m.live || now.Before(m.at) || now.Sub(m.at) > maxTrafficGap {
		return "—", "—"
	}
	return trafficSize(m.downRate) + "/s", trafficSize(m.upRate) + "/s"
}

func (m trafficMeter) totals() string {
	if !m.measured {
		return "流量统计 · 暂无有效采样"
	}
	label := tr("累计", "Total")
	if m.partial {
		label = tr("部分累计", "Partial total")
	}
	return fmt.Sprintf("%s    ↓ %s    ↑ %s", label, trafficSize(float64(m.down)), trafficSize(float64(m.up)))
}
