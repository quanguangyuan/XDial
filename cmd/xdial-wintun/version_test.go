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

func TestAppVersion(t *testing.T) {
	savedRev, savedName, savedBuild := buildRevision, buildVersion, buildNumber
	defer func() { buildRevision, buildVersion, buildNumber = savedRev, savedName, savedBuild }()
	buildRevision = "123abcd0123456789abcdef0123456789abcdef0"
	buildVersion, buildNumber = "0.1.0", "1187"
	v, ok := runningVersion()
	if !ok || v.label() != "0.1.0 (1187)" || v.dotted() != "0.1.0.1187" || v.build != 1187 {
		t.Fatal("stamped version", v, ok)
	}
	if panelVersion() != "0.1.0 (1187) · 123abcd" || settingsVersion() != "0.1.0 (1187)" ||
		diagnosticVersion() != "XDial Wintun 实验版 · 0.1.0 (1187) · "+buildRevision {
		t.Fatal(panelVersion(), settingsVersion(), diagnosticVersion())
	}
	for _, bad := range [][2]string{{"0.1", "1"}, {"0.1.0.1", "1"}, {"0.01.0", "1"}, {"0.1.0", "0"}, {"0.1.0", "65536"},
		{"0.1.0", "-1"}, {"0.1.x", "1"}, {"", ""}, {"0.1.0", "01"}, {"0.1.0", " 1"}} {
		if _, ok := parseAppVersion(bad[0], bad[1]); ok {
			t.Error("accepted", bad)
		}
	}
	// A version without a trusted revision is not shown.
	buildRevision = "x"
	if _, ok := runningVersion(); ok || !strings.Contains(panelVersion(), "未标版本") {
		t.Fatal("version without revision")
	}
}
