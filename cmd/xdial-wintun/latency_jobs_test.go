package main

import (
	"slices"
	"testing"
	"time"
)

func TestLatencyJobsSnapshot(t *testing.T) {
	c, rows := latencyDemoCatalog()
	full := c.latencyScope(rows)
	filtered := c.latencyScope(filterMembers(rows, "自动", nil, false))
	if !slices.Equal(full.targets, []string{"shared", "a", "b"}) || !slices.Equal(filtered.targets, []string{"shared", "b"}) {
		t.Fatal(full, filtered)
	}
	var s latencyJobs
	all := latencyControl{group: "g"}
	list := latencyControl{group: "g", filtered: true}
	one := latencyControl{group: "g", line: "fixed"}
	a := s.start(all, full)
	b := s.start(list, filtered)
	d := s.start(one, c.latencyExit("fixed").scope)
	filtered.targets[1] = "a"
	if s.start(list, full) != b || b.total != 2 || b.pending["a"] != nil || b.pending["b"] == nil {
		t.Fatal("filter replaced the running list")
	}
	if len(s.probes) != 3 || s.probes["shared"].owners != 3 || a.total != 3 || d.total != 1 || s.active[latencyControl{group: "other"}] != nil {
		t.Fatal("wrong ownership")
	}
	if s.start(latencyControl{group: "g", line: "auto"}, c.latencyExit("auto").scope) != nil || len(s.active) != 3 {
		t.Fatal("automatic row expanded")
	}
	s.stop(all, b)
	if s.active[all] != a {
		t.Fatal("foreign stop")
	}
	s.stop(all, a)
	if len(s.probes) != 2 || s.probes["a"] != nil || s.probes["shared"].owners != 2 || s.probes["b"].owners != 1 {
		t.Fatal("cancelled another job")
	}
	s.finish(s.probes["shared"], latencyResult{at: time.Now(), milliseconds: 42})
	if s.active[one] != nil || len(b.pending) != 1 || b.total != 2 || s.start(list, latencyScope{}) != b {
		t.Fatal("lost count or failed to finish a shared probe")
	}
	s.finish(s.probes["b"], latencyResult{at: time.Now(), milliseconds: 42})
	if len(s.active)+len(s.probes) != 0 || s.start(list, full) == b {
		t.Fatal("finished job retained")
	}
}

func TestLatencyJobsLateActions(t *testing.T) {
	var s latencyJobs
	key := latencyControl{group: "g"}
	scope := latencyScope{targets: []string{"x", "", "x"}}
	old := s.start(key, scope)
	p := old.pending["x"]
	if old.total != 1 || p.owners != 1 {
		t.Fatal("duplicate target")
	}
	s.stop(key, old)
	if len(s.probes)+len(s.active) != 0 || p.owners != 0 {
		t.Fatal("last owner left a probe")
	}
	current := s.start(key, scope)
	s.stop(key, old)
	s.finish(p, latencyResult{at: time.Now(), milliseconds: 42})
	if s.active[key] != current || current.pending["x"] == p || len(s.probes) != 1 {
		t.Fatal("stale stop or completion")
	}
	other := latencyControl{group: "other"}
	s.start(other, scope)
	s.finish(s.probes["x"], latencyResult{at: time.Now(), milliseconds: 42})
	if len(s.probes)+len(s.active) != 0 {
		t.Fatal("shared completion incomplete")
	}
}

func TestLatencyResultIsolation(t *testing.T) {
	var s latencyJobs
	c, rows := latencyDemoCatalog()
	group := latencyControl{group: "all"}
	row := latencyControl{line: "fixed"}
	s.start(group, c.latencyScope(rows))
	s.start(row, c.latencyExit("fixed").scope)
	first := s.probes["shared"]
	at := time.Date(2026, 12, 15, 9, 8, 7, 0, time.UTC)
	good := latencyResult{at: at, milliseconds: 31}
	s.finish(first, good)
	if s.results["shared"].label() != "模拟 · 31 ms · 09:08:07" || len(s.results) != 1 || s.results["a"].label() != "未测速" {
		t.Fatal("incorrect result or time")
	}
	retry := s.start(row, c.latencyExit("fixed").scope)
	late := s.probes["shared"]
	s.stop(row, retry)
	failed := latencyResult{at: at.Add(time.Second), timeout: true}
	s.finish(late, failed)
	if s.results["shared"] != good {
		t.Fatal("late result overwrote prior measurement")
	}
	s.start(row, c.latencyExit("fixed").scope)
	s.finish(s.probes["shared"], failed)
	s.finish(first, good)
	if s.results["shared"].label() != "模拟 · 失败 · 超时 · 09:08:08" {
		t.Fatal("stale result replaced failure")
	}
}
