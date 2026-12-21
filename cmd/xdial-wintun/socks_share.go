package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Local SOCKS5 sharing follows the Mac LocalSOCKSShare: the port listens on
// 127.0.0.1 only, without authentication, for TCP CONNECT and UDP ASSOCIATE,
// and its traffic follows the committed scene's ordinary rules. The default
// port and range are the Mac ones. Unlike the Mac "system-wide" mode, the
// Windows switch and port apply on the next connection only: a running
// session keeps the listener it was reviewed with.
const (
	socksShareDefaultPort = 5181
	socksShareMinPort     = 1024
	socksShareMaxPort     = 65535
	socksShareTag         = "xdial-socks-share"
	// socksShareMarker follows the reviewed "+scene:" request on its own
	// line. The worker accepts the port only as part of that request.
	socksShareMarker = "\n+socks:"
)

func validSOCKSPort(p int) bool { return p >= socksShareMinPort && p <= socksShareMaxPort }

// socksPort is the saved port, or the Mac default when unset or invalid.
func (p startupPrefs) socksPort() int {
	if validSOCKSPort(p.SOCKSPort) {
		return p.SOCKSPort
	}
	return socksShareDefaultPort
}

// sharePort is the port the next dial opens, or 0 when sharing is off.
func (p startupPrefs) sharePort() int {
	if !p.SOCKSShare {
		return 0
	}
	return p.socksPort()
}

func parseSOCKSPort(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	return n, err == nil && validSOCKSPort(n)
}

// packetShareRequest appends the reviewed SOCKS5 port to a packet request.
func packetShareRequest(sel systemSelection, port int) string {
	return withShare(packetRequest(sel), port)
}

// withShare appends the reviewed SOCKS5 port to a VPN or proxy-only request.
func withShare(base string, port int) string {
	if port == 0 {
		return base
	}
	return fmt.Sprintf("%s%s%d", base, socksShareMarker, port)
}

// splitPacketShare separates the optional port from a packet request. A
// malformed or out-of-range port rejects the whole request.
func splitPacketShare(body string) (string, int, error) {
	base, tail, has := strings.Cut(body, socksShareMarker)
	if !has {
		return body, 0, nil
	}
	port, err := strconv.Atoi(tail)
	if err != nil || !validSOCKSPort(port) || strconv.Itoa(port) != tail {
		return "", 0, errChanged
	}
	return base, port, nil
}

var errShareConfig = errors.New("invalid packet configuration for local SOCKS5")

// shareSOCKS adds the loopback SOCKS5 inbound to a compiled packet config.
// The scene rules carry no inbound condition, so they apply to it as to the
// TUN inbound. One rule after DNS hijacking resolves the SOCKS client's
// domain names through the same DNS rules the TUN path uses, so IP rules
// also see them. It only applies to this inbound.
func shareSOCKS(cfg string, port int) (string, error) {
	if !validSOCKSPort(port) {
		return "", errShareConfig
	}
	var doc map[string]json.RawMessage
	var in []map[string]any
	var route map[string]json.RawMessage
	var rules []json.RawMessage
	if json.Unmarshal([]byte(cfg), &doc) != nil || json.Unmarshal(doc["inbounds"], &in) != nil || len(in) != 1 || in[0]["type"] != "tun" ||
		json.Unmarshal(doc["route"], &route) != nil || json.Unmarshal(route["rules"], &rules) != nil {
		return "", errShareConfig
	}
	hijack := -1
	for i, raw := range rules {
		var r struct {
			Action  string          `json:"action"`
			Inbound json.RawMessage `json:"inbound"`
		}
		// A compiled scene never names an inbound. If one did, the new
		// inbound could escape it, so refuse instead of guessing.
		if json.Unmarshal(raw, &r) != nil || r.Inbound != nil {
			return "", errShareConfig
		}
		if r.Action == "hijack-dns" && hijack < 0 {
			hijack = i
		}
	}
	if hijack < 0 {
		return "", errShareConfig
	}
	in = append(in, map[string]any{"type": "socks", "tag": socksShareTag, "listen": "127.0.0.1", "listen_port": port})
	resolve, err := json.Marshal(map[string]any{"inbound": []string{socksShareTag}, "action": "resolve"})
	if err != nil {
		return "", errShareConfig
	}
	rules = append(rules[:hijack+1], append([]json.RawMessage{resolve}, rules[hijack+1:]...)...)
	if doc["inbounds"], err = json.Marshal(in); err != nil {
		return "", errShareConfig
	}
	if route["rules"], err = json.Marshal(rules); err != nil {
		return "", errShareConfig
	}
	if doc["route"], err = json.Marshal(route); err != nil {
		return "", errShareConfig
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return "", errShareConfig
	}
	return string(out), nil
}

// socksShareStatus is the 通用 status line under 同时开放本机 SOCKS5.
func socksShareStatus(st generalState) string {
	want := st.prefs.sharePort()
	if st.connected {
		if st.sessionSOCKS != want {
			return "当前连接仍按原设置运行，重连后生效。"
		}
		if want == 0 {
			return "其他本机程序可经此端口按当前场景分流。"
		}
		address := fmt.Sprintf("127.0.0.1:%d", want)
		switch {
		case !st.socksKnown:
			return "暂时无法确认监听状态"
		case st.socksListening:
			return "正在监听 " + address
		}
		return fmt.Sprintf("端口 %d 未在监听，可能已被其他程序占用。重连后再试。", want)
	}
	if want == 0 {
		return "其他本机程序可经此端口按当前场景分流。"
	}
	return fmt.Sprintf("连接后开始监听 127.0.0.1:%d", want)
}
