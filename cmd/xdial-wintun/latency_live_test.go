package main

import (
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/config"
)

func liveProfile() *config.Profile {
	tr := func(id string) config.Line {
		return config.Line{ID: id, Name: id, Type: config.LineTypeTrojan, Enabled: true, TrojanServer: id + ".invalid", TrojanPort: 443, TrojanPassword: "synthetic-only"}
	}
	return &config.Profile{ActiveScenarioID: "s", Lines: []config.Line{
		tr("a"), tr("b"), tr("c"), tr("d"),
		{ID: "vpn", Type: config.LineTypeVPN, Enabled: true, VPNServer: "vpn.invalid"},
		{ID: "fixed", Type: config.LineTypeSelector, Enabled: true, GroupMembers: []string{"b", "c"}, GroupDefault: "c"},
		{ID: "auto", Type: config.LineTypeURLTest, Enabled: true, GroupMembers: []string{"d"}},
	}, Scenarios: []config.Scenario{{ID: "s", DefaultLineID: "vpn", Bindings: []config.RuleBinding{{RuleSetID: "r1", LineID: "a"}, {RuleSetID: "r2", LineID: "fixed"}, {RuleSetID: "r3", LineID: "auto"}, {RuleSetID: "r4", LineID: "direct"}}}}}
}

func TestInUseLinesFollowFixedSelection(t *testing.T) {
	got := inUseLines(liveProfile())
	if !slices.Equal(got, []string{"a", "c"}) {
		t.Fatalf("in-use lines = %v, want [a c]: VPN, Direct, automatic groups and unselected members are not probed", got)
	}
}

func waitDrain(t *testing.T, lr *latencyRunner, now time.Time) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for len(lr.jobs.probes) > 0 && time.Now().Before(deadline) {
		lr.drain(now)
		time.Sleep(time.Millisecond)
	}
	if len(lr.jobs.probes) > 0 {
		t.Fatal("probes did not finish")
	}
}

func TestLatencyRunnerProbesOnceAndLabels(t *testing.T) {
	p := liveProfile()
	lines := map[string]config.Line{}
	for _, l := range p.Lines {
		lines[l.ID] = l
	}
	var calls, running, peak atomic.Int32
	probe := func(l config.Line, _ string) latencyResult {
		calls.Add(1)
		if n := running.Add(1); n > peak.Load() {
			peak.Store(n)
		}
		time.Sleep(5 * time.Millisecond)
		running.Add(-1)
		if l.ID == "b" {
			return latencyResult{at: time.Now(), timeout: true}
		}
		return latencyResult{at: time.Now(), milliseconds: 42}
	}
	lr := newLatencyRunner([32]byte{1})
	scope := latencyScope{targets: []string{"a", "b", "c", "d"}}
	lr.start(latencyControl{group: "list"}, scope, lines, func(string) string { return "" }, probe)
	// The same target requested by another control shares the probe.
	lr.start(latencyControl{line: "a"}, latencyScope{targets: []string{"a"}}, lines, func(string) string { return "" }, probe)
	if lr.label("a") != "测速中…" {
		t.Fatal("running label", lr.label("a"))
	}
	waitDrain(t, lr, time.Now())
	if calls.Load() != 4 || peak.Load() > latencyParallel {
		t.Fatalf("calls %d peak %d", calls.Load(), peak.Load())
	}
	if lr.label("a") != "42 ms" || lr.label("b") != "超时" || lr.fails["b"] != 1 || lr.fails["a"] != 0 {
		t.Fatal("labels", lr.label("a"), lr.label("b"), lr.fails)
	}
	// A result from an older catalog revision is dropped.
	stale := newLatencyRunner([32]byte{2})
	stale.start(latencyControl{group: "list"}, latencyScope{targets: []string{"a"}}, lines, func(string) string { return "" }, probe)
	stale.revision = [32]byte{3}
	time.Sleep(20 * time.Millisecond)
	stale.drain(time.Now())
	if stale.jobs.results["a"].ok() {
		t.Fatal("stale result applied")
	}
}

func TestLatencyMonitorRetriesAndAlerts(t *testing.T) {
	p := liveProfile()
	lines := map[string]config.Line{}
	for _, l := range p.Lines {
		lines[l.ID] = l
	}
	healthy := atomic.Bool{}
	probe := func(l config.Line, _ string) latencyResult {
		if l.ID == "c" || healthy.Load() {
			return latencyResult{at: time.Now(), milliseconds: 30}
		}
		return latencyResult{at: time.Now()}
	}
	lr := newLatencyRunner([32]byte{1})
	inUse := inUseLines(p)
	now := time.Unix(1000, 0)
	run := func(due []string) {
		for _, id := range due {
			lr.start(latencyControl{group: "monitor", line: id}, latencyScope{targets: []string{id}}, lines, func(string) string { return "" }, probe)
		}
		waitDrain(t, lr, now)
	}
	if due := lr.watch(now, inUse); !slices.Equal(due, inUse) {
		t.Fatal("untested in-use lines not scheduled", due)
	}
	run([]string{"a", "c"})
	if f, _ := lr.alerting(inUse); len(f) != 0 {
		t.Fatal("one failure must not alert")
	}
	if due := lr.watch(now.Add(4*time.Second), inUse); len(due) != 0 {
		t.Fatal("retried before five seconds", due)
	}
	now = now.Add(5 * time.Second)
	due := lr.watch(now, inUse)
	if !slices.Equal(due, []string{"a"}) {
		t.Fatal("first retry", due)
	}
	run(due)
	if f, all := lr.alerting(inUse); !slices.Equal(f, []string{"a"}) || all {
		t.Fatal("alert after two failures", f, all)
	}
	if due := lr.watch(now.Add(59*time.Second), inUse); len(due) != 0 {
		t.Fatal("retried before sixty seconds", due)
	}
	now = now.Add(60 * time.Second)
	healthy.Store(true)
	run(lr.watch(now, inUse))
	if f, _ := lr.alerting(inUse); len(f) != 0 {
		t.Fatal("alert kept after success", f)
	}
	if due := lr.watch(now.Add(time.Hour), inUse); len(due) != 0 {
		t.Fatal("healthy line retested in a loop", due)
	}
	lr.unwatch()
	if f, _ := lr.alerting(inUse); f != nil {
		t.Fatal("alert survived disconnect")
	}
}

func TestStopDropsQueuedProbesExceptShared(t *testing.T) {
	lr := newLatencyRunner([32]byte{})
	gate := make(chan struct{})
	var calls atomic.Int32
	probe := func(l config.Line, _ string) latencyResult {
		calls.Add(1)
		<-gate
		return latencyResult{at: time.Now(), milliseconds: 5}
	}
	start := func(k string, ids ...string) *latencyJob {
		lines := map[string]config.Line{}
		for _, id := range ids {
			lines[id] = config.Line{ID: id}
		}
		return lr.start(latencyControl{group: k}, latencyScope{targets: ids}, lines, func(string) string { return "" }, probe)
	}
	start("block", "a", "b", "c")
	job := start("list", "skip", "shared", "restart")
	start("another", "shared")
	lr.jobs.stop(latencyControl{group: "list"}, job)
	start("new", "restart")
	close(gate)
	waitDrain(t, lr, time.Now())
	if calls.Load() != 5 || !lr.jobs.results["shared"].ok() || !lr.jobs.results["restart"].ok() || lr.jobs.results["skip"].ok() || len(lr.launched) > 0 {
		t.Fatal(calls.Load(), lr.jobs.results)
	}
}
