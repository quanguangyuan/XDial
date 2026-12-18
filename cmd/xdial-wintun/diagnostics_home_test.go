package main

import (
	"strings"
	"testing"
	"time"
)

func TestHomeDiagnosticsRecordSystemConnection(t *testing.T) {
	now := time.Unix(1000, 0)
	d := diagnostics{home: true}
	for i, e := range []observation{requestLaunch, workerStarted, uplinkVerified, startingTunnel, routeReady, stopRequested, cleanupVerified} {
		d.record(e, now.Add(time.Duration(i)*time.Second))
	}
	if d.finish(0, now.Add(10*time.Second)) != 0 || d.result() != "正常断开" {
		t.Fatal(d.code, d.result())
	}
	r := d.report(now.Add(20 * time.Second))
	if !strings.Contains(r, "主页连接诊断") || strings.Contains(r, "单目标") || !strings.Contains(r, "临时网卡、路由和 DNS 已验证") || !strings.Contains(r, "就绪后观察时长　6 秒") {
		t.Fatal(r)
	}

	lost := diagnostics{home: true}
	lost.record(requestLaunch, now)
	lost.record(workerStarted, now)
	lost.record(startingTunnel, now)
	if lost.finish(homeDiagnosticCode(exitLost), now) != exitCleanup {
		t.Fatal("an unconfirmed cleanup must stay blocked", lost.code)
	}
	for in, want := range map[uint32]uint32{exitRejected: 1, exitPreflight: exitPreflight, 0: exitLost, 99: exitLost} {
		if got := homeDiagnosticCode(in); got != want {
			t.Fatal(in, got, want)
		}
	}
	if (diagnostics{}).report(now) == "" || strings.Contains((diagnostics{home: true}).report(now), "主页连接诊断") {
		t.Fatal("empty report should stay generic")
	}
}
