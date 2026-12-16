package main

func (d *loginDialog) systemHeading() string {
	return noticeOnline.title(d.scoped)
}

// This page belongs only to the worker. The normal login timer continues
// receiving stop events and health failures while the user inspects routes.
func (d *loginDialog) activePlan() *systemPlan {
	if d.system == nil || d.web == nil || d.closing || d.pending != nil {
		return nil
	}
	select {
	case <-d.web.done:
		return nil
	default:
		return d.web.systemPlan
	}
}

func (d *loginDialog) showCoverage(open bool) {
	if d.system == nil || d.viewingCoverage == open {
		return
	}
	ui := settingsDialog{hwnd: d.hwnd}
	var details, stats uintptr = 0, 5
	if open {
		plan := d.activePlan()
		if plan == nil {
			return
		}
		details, stats = 5, 0
		ui.label(loginHeading, "接入范围 · "+plan.coverage.mode())
		ui.label(loginCoverage, "返回连接状态")
		ui.label(loginCoverageSummary, plan.coverageSummary())
		ui.send(loginTarget, 0xc5, 64, 0) // EM_SETLIMITTEXT
	} else {
		ui.label(loginHeading, d.systemHeading())
		ui.label(loginCoverage, "接入范围…")
	}
	d.viewingCoverage = open
	d.viewingDNS = false
	ui.label(loginDNS, "VPN DNS")
	ui.label(loginDNSDetails, "")
	user32.NewProc("ShowWindow").Call(ui.ctrl(loginDNSDetails), 0)
	user32.NewProc("ShowWindow").Call(ui.ctrl(loginDNS), details)
	for _, id := range []uintptr{loginServerTitle, loginServer, loginElapsed, loginTraffic, loginConnections, loginFailures, loginStatus} {
		user32.NewProc("ShowWindow").Call(ui.ctrl(id), stats)
	}
	for _, id := range []uintptr{loginCoverageSummary, loginPrefixes, loginTargetTitle, loginTarget, loginTargetResult} {
		user32.NewProc("ShowWindow").Call(ui.ctrl(id), details)
		if !open && id != loginTargetTitle {
			ui.label(id, "")
		}
	}
	if open {
		d.updateTarget()
		user32.NewProc("SetFocus").Call(ui.ctrl(loginTarget))
	} else if !d.closing {
		user32.NewProc("SetFocus").Call(ui.ctrl(formCancel))
	}
}

// Keep the route filter while switching pages. DNS addresses live only
// in the authorized worker's visible detail control.
func (d *loginDialog) showDNS(open bool) {
	if !d.viewingCoverage || d.viewingDNS == open {
		return
	}
	plan := d.activePlan()
	if plan == nil {
		return
	}
	ui := settingsDialog{hwnd: d.hwnd}
	d.viewingDNS = open
	var dns, routes uintptr = 0, 5
	if open {
		dns, routes = 5, 0
		ui.label(loginHeading, "本次 VPN DNS")
		ui.label(loginDNS, "返回路由")
		d.refreshDNS()
	} else {
		ui.label(loginHeading, "接入范围 · "+plan.coverage.mode())
		ui.label(loginDNS, "VPN DNS")
		ui.label(loginDNSDetails, "")
		d.updateTarget()
	}
	for _, id := range []uintptr{loginCoverageSummary, loginPrefixes, loginTargetTitle, loginTarget, loginTargetResult} {
		user32.NewProc("ShowWindow").Call(ui.ctrl(id), routes)
	}
	user32.NewProc("ShowWindow").Call(ui.ctrl(loginDNSDetails), dns)
}

func (d *loginDialog) refreshDNS() {
	ui := settingsDialog{hwnd: d.hwnd}
	plan := d.activePlan()
	if !d.viewingDNS || plan == nil {
		ui.label(loginDNSDetails, "")
		return
	}
	text := d.web.systemDNS.details(*plan)
	if old, ok := formText(ui.ctrl(loginDNSDetails)); ok && old == text {
		return
	}
	// A refresh must not jump back to the first resolver while scrolling.
	first := ui.send(loginDNSDetails, 0xce, 0, 0) // EM_GETFIRSTVISIBLELINE
	ui.label(loginDNSDetails, text)
	if first > 0 {
		ui.send(loginDNSDetails, 0xb6, 0, uintptr(first))
	} // EM_LINESCROLL
}

func (d *loginDialog) updateTarget() {
	if !d.viewingCoverage {
		return
	}
	ui := settingsDialog{hwnd: d.hwnd}
	plan := d.activePlan()
	input, ok := formText(ui.ctrl(loginTarget))
	if plan == nil || !ok {
		ui.label(loginPrefixes, "")
		ui.label(loginTargetResult, "")
		return
	}
	ui.label(loginPrefixes, plan.matchingRoutes(input))
	ui.label(loginTargetResult, plan.explainTarget(input))
}

// A rejected plan never had an adapter. Reuse the four status rows but
// keep route lookup and all credential controls unavailable.
func (d *loginDialog) showPlanIssue(issue *systemPlanIssue) {
	ui := settingsDialog{hwnd: d.hwnd}
	d.showSession(true)
	ui.label(loginHeading, "系统 VPN 未接入")
	user32.NewProc("ShowWindow").Call(ui.ctrl(formSave), 0)
	lines := issue.details()
	for i, id := range []uintptr{loginElapsed, loginTraffic, loginConnections, loginFailures} {
		ui.label(id, lines[i])
	}
}
