package main

import (
	"fmt"
	"time"

	"github.com/kafeifei/xdial/core/config"
)

// Real line tests follow the Mac: at most three standalone probes at once,
// AnyConnect and Tailscale need the connection and are never probed here.
// Probes run on worker goroutines. Only the tray thread touches the jobs; it
// drains finished probes on its timer.
const latencyParallel = 3

// While connected, a failed in-use line is retested after at least five
// seconds, then every sixty seconds until it succeeds. Two consecutive
// failures raise the alert. A test only reports access to the test address;
// it never disconnects or switches scenes.
const (
	latencyFirstRetry = 5 * time.Second
	latencyRetry      = 60 * time.Second
	latencyAlertAfter = 2
)

type latencyDone struct {
	probe    *latencyProbe
	result   latencyResult
	revision [32]byte
}

type latencyProbeFunc func(line config.Line, target string) latencyResult

type queuedLatency struct {
	probe  *latencyProbe
	line   config.Line
	target string
	run    latencyProbeFunc
}

type latencyRunner struct {
	jobs     latencyJobs
	revision [32]byte
	done     chan latencyDone
	queue    []queuedLatency
	running  int
	launched map[*latencyProbe]bool
	// fails counts consecutive failures per line for the current revision.
	fails map[string]int
	// monitor schedules retests of the connected scene's lines.
	monitor map[string]time.Time
	noticed bool
}

func newLatencyRunner(revision [32]byte) *latencyRunner {
	return &latencyRunner{revision: revision, done: make(chan latencyDone, latencyParallel), launched: map[*latencyProbe]bool{}, fails: map[string]int{}}
}

// liveLabel is the short result shown on a line card.
func (r latencyResult) liveLabel() string {
	switch {
	case r.at.IsZero():
		return ""
	case r.milliseconds > 0:
		return fmt.Sprintf("%d ms", r.milliseconds)
	case r.timeout:
		return "超时"
	}
	return "失败"
}

func (r latencyResult) ok() bool { return !r.at.IsZero() && r.milliseconds > 0 }

// label returns what a line card shows for one line.
func (lr *latencyRunner) label(id string) string {
	if lr == nil {
		return ""
	}
	if lr.jobs.probes[id] != nil {
		return "测速中…"
	}
	return lr.jobs.results[id].liveLabel()
}

// start launches the probes of one control. lines holds the exact saved
// Lines by ID. A probe shared with a running job is not launched twice.
func (lr *latencyRunner) start(key latencyControl, scope latencyScope, lines map[string]config.Line, target func(string) string, probe latencyProbeFunc) *latencyJob {
	job := lr.jobs.start(key, scope)
	if job == nil {
		return nil
	}
	for id, p := range job.pending {
		if lr.launched[p] {
			continue
		}
		line, ok := lines[id]
		if !ok {
			lr.jobs.finish(p, latencyResult{at: time.Now()})
			continue
		}
		lr.launched[p] = true
		lr.queue = append(lr.queue, queuedLatency{p, line, target(id), probe})
	}
	lr.dispatch()
	if lr.jobs.active[key] != job {
		return nil
	}
	return job
}

// Dispatch on the tray thread. The last owner stopping a run removes its
// probe from jobs.probes. A later run with the same ID owns a different probe.
func (lr *latencyRunner) dispatch() {
	for lr.running < latencyParallel && len(lr.queue) > 0 {
		item := lr.queue[0]
		lr.queue[0] = queuedLatency{}
		lr.queue = lr.queue[1:]
		p := item.probe
		if lr.jobs.probes[p.id] != p {
			delete(lr.launched, p)
			continue
		}
		lr.running++
		revision := lr.revision
		go func() { lr.done <- latencyDone{p, item.run(item.line, item.target), revision} }()
	}
}

// drain applies finished probes. It reports whether anything changed.
func (lr *latencyRunner) drain(now time.Time) bool {
	changed := false
	defer lr.dispatch()
	for {
		select {
		case d := <-lr.done:
			lr.running--
			delete(lr.launched, d.probe)
			if d.revision != lr.revision || lr.jobs.probes[d.probe.id] != d.probe {
				continue
			}
			lr.jobs.finish(d.probe, d.result)
			if d.result.ok() {
				lr.fails[d.probe.id] = 0
				if lr.monitor != nil {
					lr.monitor[d.probe.id] = time.Time{}
				}
			} else {
				lr.fails[d.probe.id]++
				if lr.monitor != nil {
					wait := latencyRetry
					if lr.fails[d.probe.id] == 1 {
						wait = latencyFirstRetry
					}
					lr.monitor[d.probe.id] = now.Add(wait)
				}
			}
			changed = true
		default:
			return changed
		}
	}
}

// inUseLines lists the standalone-testable Lines the active scene routes to.
// A fixed group follows its saved selection; an automatic group keeps the
// sing-box native cycle; AnyConnect, Tailscale and Direct are not probed.
func inUseLines(p *config.Profile) []string {
	sc := p.ActiveScenario()
	if sc == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	var visit func(id string, depth int)
	visit = func(id string, depth int) {
		l := p.FindLine(id)
		if l == nil || !l.Enabled || seen[id] || depth > 32 {
			return
		}
		seen[id] = true
		switch {
		case l.Type == config.LineTypeSelector:
			if l.GroupDefault != "" {
				visit(l.GroupDefault, depth+1)
			} else if len(l.GroupMembers) > 0 {
				visit(l.GroupMembers[0], depth+1)
			}
		case l.IsGroup(), l.Type == config.LineTypeDirect:
		case standaloneCandidate(l):
			out = append(out, id)
		}
	}
	visit(sc.DefaultLineID, 0)
	for _, b := range sc.Bindings {
		visit(b.LineID, 0)
	}
	return out
}

// watch keeps the connected scene's lines under test. It returns the lines
// whose test is due now. Lines without a result are tested once.
func (lr *latencyRunner) watch(now time.Time, inUse []string) []string {
	if lr.monitor == nil {
		lr.monitor = map[string]time.Time{}
	}
	var due []string
	for _, id := range inUse {
		next, known := lr.monitor[id]
		if lr.jobs.probes[id] != nil {
			continue
		}
		if !known {
			if lr.jobs.results[id].at.IsZero() || lr.fails[id] > 0 {
				due = append(due, id)
			}
			lr.monitor[id] = time.Time{}
			continue
		}
		if !next.IsZero() && !now.Before(next) {
			due = append(due, id)
			lr.monitor[id] = time.Time{}
		}
	}
	return due
}

// unwatch clears the connected-session alert state after a disconnect or a
// scene switch. Results remain visible on the line cards.
func (lr *latencyRunner) unwatch() {
	lr.monitor = nil
	lr.noticed = false
	for k := range lr.jobs.active {
		if k.group == "monitor" {
			lr.jobs.stop(k, lr.jobs.active[k])
		}
	}
}

// alerting returns the in-use lines that failed repeatedly, and whether all
// of them did.
func (lr *latencyRunner) alerting(inUse []string) (failing []string, all bool) {
	if lr == nil || lr.monitor == nil {
		return nil, false
	}
	for _, id := range inUse {
		if lr.fails[id] >= latencyAlertAfter {
			failing = append(failing, id)
		}
	}
	return failing, len(failing) > 0 && len(failing) == len(inUse)
}
