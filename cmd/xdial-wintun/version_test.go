package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestRunningRevision(t *testing.T) {
	saved := buildRevision
	defer func() { buildRevision = saved }()
	const commit = "123abcd0123456789abcdef0123456789abcdef0"
	buildRevision = commit
	now := time.Unix(100, 0)
	var d diagnostics
	if runningRevision() != commit || !strings.Contains(d.report(now), commit) || d.n != 0 {
		t.Fatal("missing build on empty snapshot")
	}
	for _, phase := range []trayPhase{trayIdle, trayStarting, trayOnline, trayStopping, trayFailed, trayUnverified} {
		labels := (&surface{}).panel(phase, "", "", "", "", &trafficMeter{}, now)
		if labels[1].label != "Wintun 实验版 · 123abcd" {
			t.Fatal(phase, labels[1].label)
		}
	}
	d.record(requestLaunch, now)
	path, err := d.export(t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "\ufeff"+d.report(now) || strings.Count(string(data), commit) != 1 {
		t.Fatal("export revision mismatch")
	}
	for _, invalid := range []string{"", commit[:7], commit + "0", strings.ToUpper(commit), commit[:39] + "\n", commit[:38] + "/x"} {
		buildRevision = invalid
		if runningRevision() != "unknown" || !strings.Contains(panelVersion(), "未标版本") || !strings.HasPrefix(d.report(now), "XDial Wintun 实验版 · 未标版本\r\n") {
			t.Fatal("untrusted build label displayed")
		}
	}
}
