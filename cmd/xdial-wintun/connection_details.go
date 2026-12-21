package main

import (
	"fmt"
	"strings"
	"time"
)

// connectionFacts is what the tray reviewed when it started the dial, like
// the Mac connection report: the scene, its VPN line and the ordered rule
// mappings. Names come from the projected catalog. No account, password or
// rule content is kept.
type connectionFacts struct {
	sceneName, icon, lineName, server, defaultName string
	automatic                                      bool
	mappings                                       []string // "规则 → 线路" in match order
	socksPort                                      int      // 0 when local SOCKS5 sharing is off for this session
}

// The details window lists at most this many mappings, like a compact card.
const maxDetailMappings = 12

func (c catalog) connectionFacts(sel systemSelection, socksPort int) connectionFacts {
	sc := c.scene(sel.scene)
	f := connectionFacts{sceneName: sc.name, icon: sc.sceneIcon().emoji, lineName: c.line(sel.line).name, server: sel.server, automatic: c.automatic, socksPort: socksPort}
	switch f.defaultName = c.line(sc.defaultID).name; {
	case sc.defaultID == "direct":
		f.defaultName = "直连"
	case f.defaultName == "":
		f.defaultName = "默认线路"
	}
	for _, b := range c.mappings[sc.id].bindings {
		rule := ""
		for _, r := range c.rules {
			if r.id == b.rule {
				rule = r.name
				if !r.enabled {
					rule += "（已停用）"
				}
				break
			}
		}
		if rule == "" {
			rule = "未命名规则"
		}
		line := c.line(b.line).name
		if b.line == "direct" || line == "" {
			line = "直连"
		}
		f.mappings = append(f.mappings, rule+" → "+line)
	}
	return f
}

// liveFacts are read by the tray from the session's own adapter and meters
// at the moment the window opens.
type liveFacts struct {
	since, now      time.Time
	addresses, dns  []string
	reach           string
	traffic         trafficMeter
	socksListening  bool // the worker holds 127.0.0.1:socksPort
	socksConfigured bool // the port could be checked
}

func (f connectionFacts) details(l liveFacts) string {
	var b strings.Builder
	row := func(label, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%s　%s\n", label, value)
		}
	}
	mode := "手动选择"
	if f.automatic {
		mode = "自动选择"
	}
	scene := strings.TrimSpace(f.icon + " " + f.sceneName)
	row("场景　　", scene+"（"+mode+"）")
	vpn := f.lineName
	if f.server != "" {
		vpn = strings.TrimPrefix(vpn+" · "+f.server, " · ")
	}
	row("VPN 线路", vpn)
	row("默认出口", f.defaultName)
	if !l.since.IsZero() && !l.now.Before(l.since) {
		s := int(l.now.Sub(l.since).Seconds())
		row("连接时长", fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60))
	}
	addr := "未读到"
	if len(l.addresses) > 0 {
		addr = strings.Join(l.addresses, " · ")
	}
	row("本机地址", addr)
	dns := "未读到"
	if len(l.dns) > 0 {
		dns = strings.Join(l.dns, "、")
	}
	row("VPN DNS ", dns)
	row("接入范围", l.reach)
	down, up := l.traffic.rates(l.now)
	row("当前速率", "↓ "+down+"　↑ "+up)
	row("流量　　", l.traffic.totals())
	if f.socksPort > 0 {
		state := fmt.Sprintf("127.0.0.1:%d", f.socksPort)
		switch {
		case !l.socksConfigured:
			state += " · 暂时无法确认监听状态"
		case l.socksListening:
			state = "正在监听 " + state
		default:
			state += " · 未在监听（端口可能被占用），重连后再试"
		}
		row("本机 SOCKS5", state)
	}
	b.WriteString("\n分流规则（按匹配顺序）\n")
	if len(f.mappings) == 0 {
		b.WriteString("无规则映射\n")
	}
	for i, m := range f.mappings {
		if i == maxDetailMappings {
			fmt.Fprintf(&b, "另有 %d 条未列出，可在设置的「场景」页查看。\n", len(f.mappings)-i)
			break
		}
		fmt.Fprintf(&b, "%d. %s\n", i+1, m)
	}
	fmt.Fprintf(&b, "其余流量 → %s\n", f.defaultName)
	b.WriteString("\n场景与线路为本次连接开始时的配置；地址、DNS 和流量读自本次连接的临时网卡。不含账号或密码。")
	return b.String()
}
