package main

import (
	"fmt"

	"github.com/kafeifei/xdial/core/config"
)

// shownLine is one line the connected scene uses, listed under the traffic
// pill like the Mac connection overview: the default line first, then each
// rule's line in match order. A fixed group shows the member it selects; an
// automatic group is listed by its own name and has no single exit. tag is the
// running sing-box outbound, empty when there is none to ask.
type shownLine struct {
	id, name, tag string
	// via lists the group IDs that resolved to this line, so a rule that
	// points at a group shows the member's latency.
	via []string
}

func connectedLines(p *config.Profile) []shownLine {
	sc := p.ActiveScenario()
	if sc == nil {
		return nil
	}
	var out []shownLine
	index := map[string]int{}
	add := func(l shownLine, via []string) {
		if i, ok := index[l.id]; ok {
			out[i].via = appendNew(out[i].via, via...)
			return
		}
		l.via = appendNew(nil, via...)
		index[l.id] = len(out)
		out = append(out, l)
	}
	var visit func(id string, via []string)
	visit = func(id string, via []string) {
		if id == "direct" {
			add(shownLine{id: id, name: "直连", tag: "direct"}, via)
			return
		}
		l := p.FindLine(id)
		if l == nil || !l.Enabled || len(via) > 32 {
			return
		}
		switch {
		case l.Type == config.LineTypeSelector:
			next := l.GroupDefault
			if next == "" && len(l.GroupMembers) > 0 {
				next = l.GroupMembers[0]
			}
			if next != "" && next != id {
				visit(next, append(append([]string(nil), via...), id))
			}
		case l.IsGroup():
			add(shownLine{id: id, name: l.Name}, via)
		case l.Type == config.LineTypeDirect:
			add(shownLine{id: id, name: l.Name, tag: "direct"}, via)
		case l.Type == config.LineTypeVPN:
			add(shownLine{id: id, name: l.Name, tag: "vpn"}, via)
		case l.Type == config.LineTypeTailscale:
			add(shownLine{id: id, name: l.Name, tag: "tailscale-" + id}, via)
		default:
			add(shownLine{id: id, name: l.Name, tag: "proxy-" + id}, via)
		}
	}
	visit(sc.DefaultLineID, nil)
	for _, b := range sc.Bindings {
		visit(b.LineID, nil)
	}
	return out
}

func appendNew(list []string, values ...string) []string {
	for _, v := range values {
		seen := false
		for _, x := range list {
			seen = seen || x == v
		}
		if !seen {
			list = append(list, v)
		}
	}
	return list
}

// liveLine is a drawn row: a status dot, the name, the exit address and the
// latency. failing marks a line in the alert.
type liveLine struct {
	id, name, address, latency string
	failing, retest            bool
}

// liveRoute is one 分流规则 row: rule → outlet line and its latency.
type liveRoute struct {
	rule, line, latency string
}

// The overview lists at most this many rules; the rest stay in 连接详情.
const maxPanelRoutes = 8

// panelRoutes lists the enabled rules of a scene in match order with the
// line each one leaves through. latency reads a line's current label.
func (c catalog) panelRoutes(sc sceneRow, latency func(string) string) []liveRoute {
	var out []liveRoute
	for _, b := range c.mappings[sc.id].bindings {
		rule := ""
		for _, r := range c.rules {
			if r.id == b.rule && r.enabled {
				rule = r.name
				break
			}
		}
		if rule == "" {
			continue
		}
		line := c.line(b.line).name
		if b.line == "direct" || line == "" {
			line = "直连"
		}
		out = append(out, liveRoute{rule: rule, line: line, latency: latency(b.line)})
	}
	if len(out) > maxPanelRoutes {
		more := len(out) - maxPanelRoutes
		out = append(out[:maxPanelRoutes], liveRoute{rule: tr(fmt.Sprintf("另有 %d 条规则", more), fmt.Sprintf("%d more rules", more))})
	}
	return out
}

// lineHealth is the Mac LineHealthAlert: the failing in-use line names and
// whether every in-use line failed. retrying is set while a retest runs.
type lineHealth struct {
	names         []string
	all, retrying bool
}

func (h lineHealth) alerting() bool { return len(h.names) > 0 }

func (h lineHealth) summary() string {
	if h.all {
		return "所有使用中的线路测速连续失败"
	}
	return "部分线路测速连续失败"
}

// tint is the alert color on the dark dial header.
func (h lineHealth) heroTint() uint32 {
	switch {
	case !h.alerting():
		return heroSuccess
	case h.all:
		return heroDanger
	}
	return heroWarning
}

// bandTint is the alert color on the panel canvas.
func (h lineHealth) bandTint() uint32 {
	if h.all {
		return panelDanger
	}
	return panelWarning
}
