package main

import (
	"strings"
	"testing"
	"time"
)

func TestHomePanel(t *testing.T) {
	c := catalog{scenes: []sceneRow{{id: "s", name: "Office", defaultID: "direct"}, {}, {}, {}}, active: "s"}
	for _, p := range []homePanel{{}, {expanded: true}, {details: true, internet: true}} {
		h := p.height(c)
		s := surface{w: 360, h: h, scale: 1, pix: make([]uint32, 360*h)}
		labels := s.homeView(p, c, trayView{phase: trayOnline}, "已连接", "00:02:11", "", "账号", "已保存", trafficMeter{}, time.Now())
		for _, l := range labels {
			if l.y+l.h > h || l.x+l.w > 360 || strings.Contains(l.label, "F2 #") {
				t.Fatalf("%+v", l)
			}
		}
	}
}
