package main

import "fmt"

// These fields describe one saved selection. Connection state is owned by
// the dial, even when the configured VPN is usable.
type sceneCard struct {
	scene, outlet, vpn, origin, problem string
	bindings                            int
}

// Keep the full F2/F3 order, including disabled entries. A repaint only
// needs two lines, so avoid building a map of all display labels per frame.
func (c catalog) cardLine(id string) (string, lineRow) {
	if id == "" {
		return "未指定", lineRow{}
	}
	for i, l := range c.lines {
		if l.id == id {
			return fmt.Sprintf("F3 #%d · %s", i+1, previewLabel(l.name)), l
		}
	}
	return "线路未找到", lineRow{}
}

func (c catalog) sceneCard(id string) sceneCard {
	card := sceneCard{scene: "选择场景", outlet: "未指定", vpn: "无"}
	for i, sc := range c.scenes {
		if id == "" || sc.id != id {
			continue
		}
		card.scene = fmt.Sprintf("F2 #%d · %s", i+1, previewLabel(sc.name))
		card.bindings = sc.bindings
		if sc.subscriptionDefault {
			card.outlet = "订阅出口（只读）"
		} else {
			card.outlet, _ = c.cardLine(sc.defaultID)
		}
		choice := c.savedVPN(sc)
		if choice.lineID == "" {
			return card
		}
		var line lineRow
		card.vpn, line = c.cardLine(choice.lineID)
		card.origin = c.vpnOrigin(choice)
		switch {
		case line.id == "":
			card.problem = "线路未找到"
		case !line.enabled:
			card.problem = "已停用"
		case line.insecure:
			card.problem = "证书不安全"
		case !line.usable():
			card.problem = "配置不可拨"
		}
		return card
	}
	return card
}

func (s sceneCard) details() string {
	vpn := s.vpn
	if s.problem != "" && s.problem != s.vpn {
		vpn += "（" + s.problem + "）"
	}
	if s.origin != "" {
		vpn += "\n选择依据　" + s.origin
	}
	return fmt.Sprintf("%s\n默认出口　%s · %d 条绑定\n单目标 VPN　%s", s.scene, s.outlet, s.bindings, vpn)
}

func (c catalog) description() string {
	return "当前场景　" + c.sceneCard(c.active).details() + "\n\n以上为配置选择。连接状态请看拨盘。仅支持指定的单个 IPv4 地址，完整规则集与 DNS 策略尚未启用。"
}

func (c catalog) cards(autoStatus string) []panelText {
	s := c.sceneCard(c.active)
	if c.automatic {
		s.scene = "自动 · " + s.scene
	}
	label, detail := s.vpn, "单目标 VPN · "+s.origin
	if s.origin == "" {
		label, detail = "管理线路", "当前场景无可用 VPN"
	} else if s.problem != "" {
		detail = s.problem + " · " + s.origin
	}
	rows := []panelText{
		{71, 253, 231, 22, 15, 650, panelInk, s.scene},
		{71, 275, 232, 22, 12, 400, panelMuted, fmt.Sprintf("%d 条绑定 · 默认 %s", s.bindings, s.outlet)},
		{71, 318, 231, 22, 15, 650, panelInk, label},
		{71, 340, 232, 22, 12, 400, panelMuted, detail},
	}
	if c.automatic && autoStatus != "" {
		rows[0].y, rows[0].h = 249, 19
		rows[1].y, rows[1].h = 268, 16
		rows = append(rows, panelText{71, 284, 232, 16, 12, 400, panelMuted, autoStatus})
	}
	return rows
}
