package main

import (
	"slices"
	"testing"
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
	s.finish(s.probes["shared"])
	if s.active[one] != nil || len(b.pending) != 1 || b.total != 2 || s.start(list, latencyScope{}) != b {
		t.Fatal("lost count or failed to finish a shared probe")
	}
	s.finish(s.probes["b"])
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
	s.finish(p)
	if s.active[key] != current || current.pending["x"] == p || len(s.probes) != 1 {
		t.Fatal("stale stop or completion")
	}
	other := latencyControl{group: "other"}
	s.start(other, scope)
	s.finish(s.probes["x"])
	if len(s.probes)+len(s.active) != 0 {
		t.Fatal("shared completion incomplete")
	}
}
