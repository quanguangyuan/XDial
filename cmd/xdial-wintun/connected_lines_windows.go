package main

import (
	"fmt"
	"net/netip"
	"reflect"
	"time"

	"github.com/kafeifei/xdial/core/config"
)

// Retain the reviewed inputs for this dial independently of edits in Settings.
type activeConnection struct {
	*connectionLines
	catalog catalog
	runner  *latencyRunner
}

// Results and pending slots belong to the tray thread. Each new dial owns a
// different mapping, so a previous worker cannot complete a new request.
type lineNetState struct {
	addr        map[string]string
	addrFailed  map[string]bool
	ms          map[string]int
	busy, asked map[string]bool
	queue       []probeRequest
	pending     [latencyParallel]probeRequest
}

var lineNet lineNetState

func lineNetReady() {
	if lineNet.addr == nil {
		lineNet.addr, lineNet.addrFailed, lineNet.ms = map[string]string{}, map[string]bool{}, map[string]int{}
		lineNet.busy, lineNet.asked = map[string]bool{}, map[string]bool{}
	}
}

func probeLineNet(l shownLine, address, latency bool) {
	a := tray.session.active
	if a == nil || l.tag == "" || lineNet.busy[l.id] || (!address && !latency) {
		return
	}
	lineNetReady()
	for i, shown := range a.shown {
		if shown.id != l.id {
			continue
		}
		req := probeRequest{index: uint32(i)}
		if address {
			req.flags |= probeAddress
		}
		if latency {
			req.flags |= probeLatency
			delete(lineNet.ms, l.id)
		}
		lineNet.busy[l.id] = true
		lineNet.queue = append(lineNet.queue, req)
		return
	}
}

func drainLineNet(active *activeConnection) {
	changed := false
	for i, slot := range tray.session.probes.slots {
		q := lineNet.pending[i]
		if q.flags != 0 {
			reply, ready := slot.receive()
			if !ready {
				continue
			}
			id := active.shown[q.index].id
			delete(lineNet.busy, id)
			if q.flags&probeAddress != 0 {
				addr := netip.AddrFrom4(reply.ipv4)
				lineNet.addrFailed[id] = addr.IsUnspecified()
				if !addr.IsUnspecified() {
					lineNet.addr[id] = addr.String()
				}
			}
			if q.flags&probeLatency != 0 {
				lineNet.ms[id] = int(reply.ms)
			}
			lineNet.pending[i] = probeRequest{}
			changed = true
		}
		if len(lineNet.queue) > 0 {
			req := lineNet.queue[0]
			lineNet.queue = lineNet.queue[1:]
			if slot.send(req) == nil {
				lineNet.pending[i] = req
			} else {
				id := active.shown[req.index].id
				delete(lineNet.busy, id)
				if req.flags&probeAddress != 0 {
					lineNet.addrFailed[id] = true
				}
				if req.flags&probeLatency != 0 {
					lineNet.ms[id] = 0
				}
				changed = true
			}
		}
	}
	if changed {
		refreshLatencyViews()
	}
}

func showConnected(active *activeConnection, failing []string, all bool) {
	lineNetReady()
	lr, inUse := active.runner, active.inUse
	monitored, failed := map[string]bool{}, map[string]bool{}
	for _, id := range inUse {
		monitored[id] = true
	}
	for _, id := range failing {
		failed[id] = true
	}
	var rows []liveLine
	latency := map[string]string{}
	for _, l := range active.shown {
		if l.tag != "" && !lineNet.asked[l.id] {
			lineNet.asked[l.id] = true
			probeLineNet(l, true, !monitored[l.id])
		}
		lat := ""
		if monitored[l.id] {
			lat = lr.label(l.id)
		} else if l.tag != "" {
			switch ms, known := lineNet.ms[l.id]; {
			case !known:
				lat = "测速中…"
			case ms > 0:
				lat = fmt.Sprintf("%d ms", ms)
			default:
				lat = "失败"
			}
		}
		addr := lineNet.addr[l.id]
		switch {
		case l.tag == "":
			addr = ""
		case addr == "" && lineNet.addrFailed[l.id]:
			addr = "未读到出口地址"
		case addr == "":
			addr = "查询中…"
		}
		name := l.name
		if name == "" {
			name = active.catalog.line(l.id).name
		}
		rows = append(rows, liveLine{id: l.id, name: name, address: addr, latency: lat, failing: failed[l.id], retest: monitored[l.id] || l.tag != ""})
		latency[l.id] = lat
		for _, g := range l.via {
			latency[g] = lat
		}
	}
	health := lineHealth{all: all}
	for _, id := range failing {
		health.names = append(health.names, active.catalog.line(id).name)
		health.retrying = health.retrying || lr.jobs.probes[id] != nil
	}
	routes := active.catalog.panelRoutes(active.catalog.scene(active.catalog.active), func(id string) string { return latency[id] })
	drainLineNet(active)
	setConnected(health, rows, routes)
}

func setConnected(health lineHealth, rows []liveLine, routes []liveRoute) {
	if reflect.DeepEqual(home.health, health) && reflect.DeepEqual(home.lines, rows) && reflect.DeepEqual(home.routes, routes) {
		return
	}
	before := home.height(tray.catalog)
	home.health, home.lines, home.routes = health, rows, routes
	if home.height(tray.catalog) != before {
		layoutPanel()
	}
	refreshTray()
}

// clearConnected forgets the overview after a disconnect.
func clearConnected() {
	if lineNet.addr == nil && home.lines == nil && home.routes == nil && !home.health.alerting() {
		return
	}
	lineNet = lineNetState{}
	setConnected(lineHealth{}, nil, nil)
	home.details = false
}

// retestFailingLines is 重新测速 in the alert band: retest every failing
// in-use line now, as the Mac retryFailedLines does.
func retestFailingLines() {
	active := tray.session.active
	if active == nil || active.runner.monitor == nil || tray.phase != trayOnline {
		return
	}
	lr, lines, urls, inUse := active.runner, active.lines, active.urls, active.inUse
	failing, _ := lr.alerting(inUse)
	for _, id := range failing {
		startMonitorProbe(lr, id, lines, urls)
	}
	pollLatency()
}

func startMonitorProbe(lr *latencyRunner, id string, lines map[string]config.Line, urls map[string]string) {
	if lr.jobs.probes[id] != nil {
		return
	}
	lr.monitor[id] = time.Time{}
	lr.start(latencyControl{group: "monitor", line: id}, latencyScope{targets: []string{id}}, lines, func(id string) string { return urls[id] }, probeLine)
}

// retestLine is the ↻ on one overview row.
func retestLine(id string) {
	active := tray.session.active
	if active == nil || active.runner.monitor == nil || tray.phase != trayOnline {
		return
	}
	lr, lines, urls, inUse := active.runner, active.lines, active.urls, active.inUse
	for _, m := range inUse {
		if m == id {
			startMonitorProbe(lr, id, lines, urls)
			pollLatency()
			return
		}
	}
	for _, l := range active.shown {
		if l.id == id {
			lineNetReady()
			probeLineNet(l, lineNet.addrFailed[id], true)
		}
	}
	pollLatency()
}

// connectedLine returns the overview entry of a line the connection uses.
func connectedLine(id string) (shownLine, bool) {
	active := tray.session.active
	if tray.phase != trayOnline || active == nil {
		return shownLine{}, false
	}
	for _, l := range active.shown {
		if l.id == id {
			if active.catalog.revision != tray.catalog.revision && id != "direct" {
				saved, _, ok := latencyLines()
				a, b := active.lines[id], saved[id]
				a.Name, b.Name = "", ""
				if !ok || a.ID == "" || !reflect.DeepEqual(a, b) {
					return shownLine{}, false
				}
			}
			return l, true
		}
	}
	return shownLine{}, false
}

// lineLatencyText is the latency label of one line for the settings cards:
// the standalone test result, else the result through the running engine.
func lineLatencyText(id string) string {
	if t := latencyLabel(id); t != "" {
		return t
	}
	if _, ok := connectedLine(id); !ok || lineNet.ms == nil {
		return ""
	}
	if lineNet.busy[id] {
		return "测速中…"
	}
	switch ms, known := lineNet.ms[id]; {
	case !known:
		return ""
	case ms > 0:
		return fmt.Sprintf("%d ms", ms)
	}
	return "失败"
}

// connectedAddress is the public exit address the running engine reported.
func connectedAddress(id string) string {
	if _, ok := connectedLine(id); !ok || lineNet.addr == nil {
		return ""
	}
	return lineNet.addr[id]
}

// engineTestable reports a line only the running connection can test.
func engineTestable(id string) (shownLine, bool) {
	l, ok := connectedLine(id)
	return l, ok && l.tag != "" && tray.session.probes != nil
}

// testThroughEngine tests the listed lines that the standalone probe cannot
// reach, through the running connection. It returns how many started.
func testThroughEngine(rows []memberChoice) int {
	n := 0
	for _, row := range rows {
		c := tray.catalog.line(row.id)
		if c.id == "" || c.standalone {
			continue
		}
		if l, ok := engineTestable(row.id); ok && !lineNet.busy[row.id] {
			probeLineNet(l, lineNet.addrFailed[row.id] || lineNet.addr[row.id] == "", true)
			n++
		}
	}
	if n > 0 {
		refreshLatencyViews()
	}
	return n
}
