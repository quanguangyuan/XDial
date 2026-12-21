package main

import (
	"fmt"
	"reflect"
	"sync/atomic"
	"time"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/libbox"
)

// packetEngine is the running Wintun sing-box instance, set once it started
// and cleared before it stops. The tray only borrows it for the bounded exit
// address and latency probes of the connection overview; libbox leases the
// outbound for the probe's lifetime.
var packetEngine atomic.Pointer[libbox.Libbox]

type lineNetDone struct {
	gen              uint64
	id, addr         string
	addrDone, msDone bool
	ms               int
}

// lineNet belongs to the tray thread, except done and slots. gen drops the
// results of an earlier connection.
var lineNet = struct {
	gen         uint64
	addr        map[string]string // exit address, "" while unknown
	addrFailed  map[string]bool
	ms          map[string]int // >0 ms, <0 failed, absent while unknown
	busy, asked map[string]bool
	done        chan lineNetDone
	slots       chan struct{}
}{done: make(chan lineNetDone, 64), slots: make(chan struct{}, latencyParallel)}

func lineNetReady() {
	if lineNet.addr == nil {
		lineNet.addr, lineNet.addrFailed, lineNet.ms = map[string]string{}, map[string]bool{}, map[string]int{}
		lineNet.busy, lineNet.asked = map[string]bool{}, map[string]bool{}
	}
}

// probeLineNet asks the running engine for one line's public IPv4 exit and,
// for lines the standalone monitor does not test, its latency through the
// running outbound. Only fixed libbox endpoints and the line's test address
// are contacted.
func probeLineNet(l shownLine, address, latency bool, target string) {
	lineNetReady()
	if l.tag == "" || lineNet.busy[l.id] || (!address && !latency) {
		return
	}
	lineNet.busy[l.id] = true
	if latency {
		delete(lineNet.ms, l.id)
	}
	gen := lineNet.gen
	go func() {
		lineNet.slots <- struct{}{}
		defer func() { <-lineNet.slots }()
		d := lineNetDone{gen: gen, id: l.id, addrDone: address, msDone: latency, ms: -1}
		if eng := packetEngine.Load(); eng != nil {
			if address {
				if a, e := eng.ProbeOutboundIPForFamily(l.tag, "ipv4", 6000); e == nil {
					d.addr = a
				}
			}
			if latency {
				if ms, e := eng.TestOutbound(l.tag, target, 5000); e == nil && ms > 0 {
					d.ms = ms
				}
			}
		}
		lineNet.done <- d
	}()
}

func drainLineNet() {
	lineNetReady()
	for {
		select {
		case d := <-lineNet.done:
			if d.gen != lineNet.gen {
				continue
			}
			delete(lineNet.busy, d.id)
			if d.addrDone {
				lineNet.addr[d.id] = d.addr
				lineNet.addrFailed[d.id] = d.addr == ""
			}
			if d.msDone {
				lineNet.ms[d.id] = d.ms
			}
		default:
			return
		}
	}
}

// showConnected rebuilds the overview and the alert band of the tray panel.
func showConnected(lr *latencyRunner, failing []string, all bool, inUse []string) {
	_, urls, _, ok := latencyLines()
	if !ok {
		return
	}
	drainLineNet()
	monitored, failed := map[string]bool{}, map[string]bool{}
	for _, id := range inUse {
		monitored[id] = true
	}
	for _, id := range failing {
		failed[id] = true
	}
	var rows []liveLine
	latency := map[string]string{}
	for _, l := range latencyCache.shown {
		if l.tag != "" && !lineNet.asked[l.id] {
			lineNet.asked[l.id] = true
			probeLineNet(l, true, !monitored[l.id], urls[l.id])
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
			name = tray.catalog.line(l.id).name
		}
		rows = append(rows, liveLine{id: l.id, name: name, address: addr, latency: lat, failing: failed[l.id], retest: monitored[l.id] || l.tag != ""})
		latency[l.id] = lat
		for _, g := range l.via {
			latency[g] = lat
		}
	}
	health := lineHealth{all: all}
	for _, id := range failing {
		health.names = append(health.names, tray.catalog.line(id).name)
		health.retrying = health.retrying || lr.jobs.probes[id] != nil
	}
	routes := tray.catalog.panelRoutes(tray.catalog.scene(tray.catalog.active), func(id string) string { return latency[id] })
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
	lineNet.gen++
	lineNet.addr = nil
	setConnected(lineHealth{}, nil, nil)
	home.details = false
}

// retestFailingLines is 重新测速 in the alert band: retest every failing
// in-use line now, as the Mac retryFailedLines does.
func retestFailingLines() {
	lr := liveLatency
	lines, urls, inUse, ok := latencyLines()
	if lr == nil || lr.monitor == nil || !ok {
		return
	}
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
	lr := liveLatency
	lines, urls, inUse, ok := latencyLines()
	if lr == nil || lr.monitor == nil || !ok {
		return
	}
	for _, m := range inUse {
		if m == id {
			startMonitorProbe(lr, id, lines, urls)
			pollLatency()
			return
		}
	}
	for _, l := range latencyCache.shown {
		if l.id == id {
			lineNetReady()
			probeLineNet(l, lineNet.addrFailed[id], true, urls[id])
		}
	}
	pollLatency()
}
