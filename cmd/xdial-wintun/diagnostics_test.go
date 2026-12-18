package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestDiagnosticOutcomes(t *testing.T) {
	now := time.Unix(123456789, 0)
	for _, tc := range []struct {
		events []observation
		code   uint32
		want   string
		locked bool
	}{
		{nil, exitCancelled, "启动已取消", false},
		{[]observation{workerStarted}, exitPreflight, "出口或证书预检未通过", false},
		{[]observation{workerStarted, uplinkVerified}, exitCancelled, "连接已取消", false},
		{[]observation{workerStarted, uplinkVerified}, exitRoute, "目标路由不可用", false},
		{[]observation{workerStarted, startingTunnel, cleanupVerified}, 1, "认证或隧道启动失败", false},
		{[]observation{workerStarted, startingTunnel, routeReady, cleanupVerified}, exitLost, "会话中断", false},
		{[]observation{workerStarted, startingTunnel, routeReady, stopRequested, cleanupVerified}, 0, "正常断开", false},
		{[]observation{workerStarted, startingTunnel, routeReady, stopRequested}, 0, "清理未确认", true},
		{[]observation{workerStarted, startingTunnel}, 1, "清理未确认", true},
		{[]observation{workerStarted}, 0xffffffff, "清理未确认", true},
	} {
		var d diagnostics
		d.record(requestLaunch, now)
		for i, e := range tc.events {
			d.record(e, now.Add(time.Duration(i+1)*time.Second))
			d.record(e, now)
		}
		code := d.finish(tc.code, now.Add(11*time.Second))
		v := trayView{phase: trayStopping}
		v.finish(code)
		if v.canStart() == tc.locked || !strings.Contains(d.report(now), tc.want) || d.n != len(tc.events)+2 {
			t.Fatal(tc.want, d.report(now))
		}
		before := d.report(now)
		d.record(routeReady, now)
		d.finish(0, now)
		if d.report(now.Add(time.Hour)) != before {
			t.Fatal("terminal snapshot changed")
		}
	}
}
func TestDiagnosticExport(t *testing.T) {
	var d diagnostics
	dir := t.TempDir()
	now := time.Unix(123456789, 0)
	if _, err := d.export(dir, now); err == nil {
		t.Fatal("empty report written")
	}
	for _, e := range []observation{requestLaunch, workerStarted, uplinkVerified, startingTunnel, routeReady} {
		d.record(e, now)
	}
	end := now.Add(15 * time.Second)
	d.record(cleanupVerified, end)
	d.finish(exitLost, end)
	first, err := d.export(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := d.export(dir, now)
	if err != nil || first == second {
		t.Fatal("file replaced")
	}
	b, err := os.ReadFile(first)
	if err != nil || string(b) != "\ufeff"+d.report(now) || !strings.Contains(string(b), "15 秒") || strings.Contains(string(b), dir) || strings.Contains(string(b), "123456789") {
		t.Fatal("unexpected export")
	}
	if _, err := d.export(first, now); err == nil || strings.Contains(err.Error(), first) {
		t.Fatal("path disclosed")
	}
}
