package main

import (
	"fmt"
	"time"

	"github.com/kafeifei/xdial/core/config"
)

type latencyControl struct {
	group, line string
	filtered    bool
}

// One store per catalog revision, owned by the tray thread. Neither search
// text nor row positions are part of a button's identity. Job and probe
// pointers distinguish late actions from a new run on the same target.
type latencyJobs struct {
	results map[string]latencyResult
	active  map[latencyControl]*latencyJob
	probes  map[string]*latencyProbe
}

type latencyJob struct {
	total   int
	pending map[string]*latencyProbe
}

type latencyProbe struct {
	id     string
	owners int
}

func (s *latencyJobs) start(key latencyControl, scope latencyScope) *latencyJob {
	if j := s.active[key]; j != nil {
		return j
	}
	if s.active == nil {
		s.active = make(map[latencyControl]*latencyJob)
		s.results = make(map[string]latencyResult)
		s.probes = make(map[string]*latencyProbe)
	}
	j := &latencyJob{pending: make(map[string]*latencyProbe)}
	for _, id := range scope.targets {
		if id == "" || j.pending[id] != nil {
			continue
		}
		p := s.probes[id]
		if p == nil {
			p = &latencyProbe{id: id}
			s.probes[id] = p
		}
		p.owners++
		j.pending[id] = p
	}
	j.total = len(j.pending)
	if j.total == 0 {
		return nil
	}
	s.active[key] = j
	return j
}

func (s *latencyJobs) stop(key latencyControl, job *latencyJob) {
	if job == nil || s.active[key] != job {
		return
	}
	delete(s.active, key)
	for id, p := range job.pending {
		p.owners--
		if p.owners == 0 {
			delete(s.probes, id)
		}
	}
	clear(job.pending)
}

// Do not retain raw errors, request parameters or endpoints in results.
type latencyResult struct {
	at           time.Time
	milliseconds int
	timeout      bool
}

func (r latencyResult) label() string {
	if r.at.IsZero() {
		return "未测速"
	}
	value := "失败"
	if r.timeout {
		value = "失败 · 超时"
	} else if r.milliseconds > 0 {
		value = fmt.Sprintf("%d ms", r.milliseconds)
	}
	return "模拟 · " + value + " · " + r.at.Format("15:04:05")
}

func (s *latencyJobs) finish(p *latencyProbe, result latencyResult) {
	if p == nil || s.probes[p.id] != p {
		return
	}
	s.results[p.id] = result
	delete(s.probes, p.id)
	for key, j := range s.active {
		if j.pending[p.id] == p {
			delete(j.pending, p.id)
			p.owners--
			if len(j.pending) == 0 {
				delete(s.active, key)
			}
		}
	}
}

// This isolated graph has no endpoints or credentials. Two subgroups share
// one leaf. Only a fixed selection can resolve a single-row request.
func latencyDemoCatalog() (catalog, []memberChoice) {
	c := catalog{lines: []lineRow{
		{id: "shared", name: "共享线路", enabled: true, standalone: true, kind: config.LineTypeTrojan},
		{id: "a", name: "线路 A", enabled: true, standalone: true, kind: config.LineTypeTrojan},
		{id: "b", name: "线路 B", enabled: true, standalone: true, kind: config.LineTypeTrojan},
		{id: "fixed", name: "固定组 A", enabled: true, kind: config.LineTypeSelector},
		{id: "auto", name: "自动组 B", enabled: true, kind: config.LineTypeURLTest},
	}}
	c.groups = []groupRow{
		{id: "fixed", members: []string{"shared", "a"}, selected: "shared"},
		{id: "auto", members: []string{"shared", "b"}, automatic: true},
	}
	var rows []memberChoice
	for i, g := range c.groups {
		rows = append(rows, memberChoice{g.id, c.line(g.id).name, i + 1})
	}
	return c, rows
}
