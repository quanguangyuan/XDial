package main

func (d *loginDialog) systemHeading() string {
	if d.scoped {
		return "系统 VPN 已连接 · 场景网段"
	}
	return "系统 VPN 已连接 · 网关范围"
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
		ui.label(loginPrefixes, plan.routeList())
		ui.send(loginTarget, 0xc5, 64, 0) // EM_SETLIMITTEXT
	} else {
		ui.label(loginHeading, d.systemHeading())
		ui.label(loginCoverage, "接入范围…")
	}
	d.viewingCoverage = open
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

func (d *loginDialog) updateTarget() {
	if !d.viewingCoverage {
		return
	}
	ui := settingsDialog{hwnd: d.hwnd}
	plan := d.activePlan()
	if plan == nil {
		ui.label(loginTargetResult, "")
		return
	}
	input, ok := formText(ui.ctrl(loginTarget))
	if !ok {
		ui.label(loginTargetResult, "")
		return
	}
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
