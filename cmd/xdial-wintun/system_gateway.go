package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
)

// Pin the visible selection at F1 entry. The worker receives neither the
// library nor any account fields. A changed selection must be reviewed again.
type systemSelection struct {
	revision            [32]byte
	scene, line, server string
	temporary           bool
}

func (c catalog) systemSelection(sample bool) systemSelection {
	server := c.accountServer(sample)
	if server == "" {
		return systemSelection{}
	}
	return systemSelection{revision: c.revision, scene: c.active, line: c.selected().id, server: server}
}

func (sel systemSelection) review(c catalog, sample bool) (string, error) {
	if sel.temporary {
		line := c.line(sel.line)
		if sample || sel.revision != c.revision || sel.scene != c.active || sel.line == "" || sel.line == c.selected().id || !line.usable() || !validVPNServer(line.server) || sel.server != line.server {
			return "", errChanged
		}
		label, _ := c.cardLine(sel.line)
		return fmt.Sprintf("仅本次使用　%s\n网关　%s\n\n不会修改已保存的场景，也不应用场景规则。请在授权后的窗口核对网关并输入用户名和密码。", label, sel.server), nil
	}
	if sel != c.systemSelection(sample) {
		return "", errChanged
	}
	if sel.server == "" {
		return "请在授权后的窗口输入可信服务器、用户名和密码。", nil
	}
	card := c.sceneCard(sel.scene)
	line, _ := c.cardLine(sel.line)
	return fmt.Sprintf("当前场景　%s\nVPN 线路　%s\n网关　%s\n\n仅沿用此网关，不应用场景规则。请在授权后的窗口核对网关并输入用户名和密码。", card.scene, line, sel.server), nil
}

func (sel systemSelection) scopeReview(c catalog, count int) string {
	card := c.sceneCard(sel.scene)
	line, _ := c.cardLine(sel.line)
	return fmt.Sprintf("当前场景　%s\nVPN 线路　%s\n网关　%s\n\n场景选中 %d 个私网段，只接入网关允许的部分。直连和范围外流量沿用系统网络，不会被阻断。没有匹配的 VPN DNS 时停止。请在授权后输入账号密码。", card.scene, line, sel.server, count)
}

// Gateway plus at most 512 newline-delimited IPv4 prefixes and NUL.
type gatewayRecord [260 + maxScenePrefixes*19]byte

func encodeGateway(server string) (gatewayRecord, error) {
	var b gatewayRecord
	if _, _, err := parseGateway(server); len(server) >= len(b) || err != nil {
		return b, errChanged
	}
	copy(b[:], server)
	return b, nil
}
func (b gatewayRecord) decode() (string, error) {
	n := bytes.IndexByte(b[:], 0)
	if n <= 0 {
		return "", errChanged
	}
	server := string(b[:n])
	clean, err := encodeGateway(server)
	if err != nil || b != clean {
		return "", errChanged
	}
	return server, nil
}

func systemSignalID(id, server string) string {
	if server == "" {
		return "system-" + id
	}
	return fmt.Sprintf("system-line-%x", sha256.Sum256([]byte(id+"\x00"+server)))
}
