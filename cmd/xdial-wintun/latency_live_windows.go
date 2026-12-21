package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/libbox"
)

// liveLatency belongs to the tray thread. A new catalog revision starts a new
// runner; probes of the old one finish into its own channel and are dropped.
var liveLatency *latencyRunner

// lineAlert is the connected scene's alert text, empty when healthy.
var lineAlert string

var latencyCache struct {
	revision [32]byte
	ok       bool
	lines    map[string]config.Line
	urls     map[string]string
	inUse    []string
	shown    []shownLine
}

func latencyRunnerNow() *latencyRunner {
	if liveLatency == nil || liveLatency.revision != tray.catalog.revision {
		liveLatency = newLatencyRunner(tray.catalog.revision)
	}
	return liveLatency
}

// latencyLines reads the exact saved Lines once per catalog revision. Group
// members use their group's test address, as the Mac does.
func latencyLines() (map[string]config.Line, map[string]string, []string, bool) {
	c := &latencyCache
	if c.revision == tray.catalog.revision && c.lines != nil {
		return c.lines, c.urls, c.inUse, c.ok
	}
	c.revision, c.ok, c.lines, c.urls, c.inUse = tray.catalog.revision, false, map[string]config.Line{}, map[string]string{}, nil
	lib, e := currentLibrary()
	if e != nil || tray.catalog.checkSnapshot(lib) != nil {
		return c.lines, c.urls, nil, false
	}
	raw, e := config.ProfileLibraryRuntime(lib)
	if e != nil {
		return c.lines, c.urls, nil, false
	}
	p, e := config.ParseRuntimeProfile([]byte(raw))
	if e != nil {
		return c.lines, c.urls, nil, false
	}
	for _, l := range p.Lines {
		c.lines[l.ID] = l
	}
	for _, l := range p.Lines {
		if l.IsGroup() && l.GroupURL != "" {
			for _, m := range l.GroupMembers {
				if _, set := c.urls[m]; !set {
					c.urls[m] = l.GroupURL
				}
			}
		}
	}
	c.inUse, c.shown, c.ok = inUseLines(p), connectedLines(p), true
	return c.lines, c.urls, c.inUse, true
}

// probeLine runs the shared standalone probe: only this proxy and one
// HTTP(S) request exist. Errors keep no endpoint or credential.
func probeLine(l config.Line, target string) latencyResult {
	raw, e := json.Marshal(l)
	now := time.Now()
	if e != nil {
		return latencyResult{at: now}
	}
	out, e := libbox.ProbeStandaloneLineLatencyAtURL(string(raw), target, 5000)
	now = time.Now()
	if e != nil {
		return latencyResult{at: now, timeout: strings.Contains(e.Error(), "超时")}
	}
	var fact struct {
		Milliseconds *int `json:"milliseconds"`
	}
	if json.Unmarshal([]byte(out), &fact) != nil || fact.Milliseconds == nil {
		return latencyResult{at: now}
	}
	return latencyResult{at: now, milliseconds: max(1, *fact.Milliseconds)}
}

// toggleLatency starts the probes of one control, or stops a running one.
func toggleLatency(key latencyControl, rows []memberChoice) {
	lines, urls, _, ok := latencyLines()
	if !ok {
		showError(errChanged)
		return
	}
	lr := latencyRunnerNow()
	if j := lr.jobs.active[key]; j != nil {
		lr.jobs.stop(key, j)
		refreshLatencyViews()
		return
	}
	scope := tray.catalog.latencyScope(rows)
	if len(scope.targets) == 0 {
		message("线路测速", "所选线路需要连接后测速，或配置不完整。\n"+scope.summary(), 0x40)
		return
	}
	lr.start(key, scope, lines, func(id string) string { return urls[id] }, probeLine)
	refreshLatencyViews()
}

// latencyRunning reports a running control and its progress.
func latencyRunning(key latencyControl) (done, total int, running bool) {
	if liveLatency == nil || liveLatency.revision != tray.catalog.revision {
		return 0, 0, false
	}
	j := liveLatency.jobs.active[key]
	if j == nil {
		return 0, 0, false
	}
	return j.total - len(j.pending), j.total, true
}

func latencyLabel(id string) string {
	if liveLatency == nil || liveLatency.revision != tray.catalog.revision {
		return ""
	}
	return liveLatency.label(id)
}

// pollLatency runs on the tray timer.
func pollLatency() {
	online := homeMode() && !previewOnly() && tray.phase == trayOnline
	if liveLatency == nil && !online {
		return
	}
	lr := latencyRunnerNow()
	now := time.Now()
	changed := lr.drain(now)
	alert := ""
	if online {
		if lines, urls, inUse, ok := latencyLines(); ok {
			for _, id := range lr.watch(now, inUse) {
				lr.start(latencyControl{group: "monitor", line: id}, latencyScope{targets: []string{id}}, lines, func(id string) string { return urls[id] }, probeLine)
				changed = true
			}
			failing, all := lr.alerting(inUse)
			alert = alertText(failing)
			showConnected(lr, failing, all, inUse)
			if all && !lr.noticed {
				lr.noticed = true
				notifyUser(loadStartup().NotifyDisconnect, "线路异常", "当前连接使用的线路都连续测速失败。连接仍保持，可在设置 → 线路重新测速。")
			} else if !all {
				lr.noticed = false
			}
		}
	} else {
		if lr.monitor != nil {
			lr.unwatch()
		}
		clearConnected()
	}
	if alert != lineAlert {
		lineAlert = alert
		layoutPanel()
		refreshTray()
	}
	if changed {
		refreshLatencyViews()
	}
}

func alertText(failing []string) string {
	switch len(failing) {
	case 0:
		return ""
	case 1:
		name := tray.catalog.line(failing[0]).name
		return tr("「"+name+"」连续测速失败", "Latency tests keep failing on “"+name+"”")
	}
	return tr(fmt.Sprintf("%d 条线路连续测速失败", len(failing)), fmt.Sprintf("Latency tests keep failing on %d lines", len(failing)))
}

// refreshLatencyViews repaints line cards without rebuilding the list, so an
// expanded card keeps its edits.
func refreshLatencyViews() {
	s := settingsWindow
	if s != nil && !tray.quitting && s.scenesShown() {
		// The 场景 pickers show latency; nothing else on the page changes.
		user32.NewProc("InvalidateRect").Call(s.ctrl(prefsRows), 0, 0)
		return
	}
	if s == nil || tray.quitting || s.page != settingsLines {
		return
	}
	s.buildLineCards(s.rows)
	user32.NewProc("InvalidateRect").Call(s.ctrl(prefsRows), 0, 0)
	s.buttons()
}
