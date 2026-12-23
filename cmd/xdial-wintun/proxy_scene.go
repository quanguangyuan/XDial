package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/kafeifei/xdial/core/config"
	"sslcon/session"
)

// A proxy-only scene routes through Trojan, Shadowsocks, VMess or AnyTLS
// lines (and groups of them) with no AnyConnect line. It needs no account and
// no VPN session. Like the Mac client it captures the host's traffic and lets
// the scene's rules choose direct or a proxy; every proxy server address the
// scene can dial is resolved once beforehand and kept outside the capture.
const proxyMarker = "+proxy:"

var (
	errProxyNone    = errors.New("此场景实际全部直连，无需连接。")
	errProxyResolve = errors.New("无法解析代理服务器的 IPv4 地址，未创建临时网卡。请检查网络和线路地址后再连接。")
	errProxyServers = errors.New("代理服务器地址不可用：只支持 IPv4 单播地址（不支持 IPv6 服务器），场景内最多 12 个地址。请检查场景用到的代理线路。")
	errProxyPlan    = errors.New("本机路由与临时网卡的保留地址冲突，或代理服务器地址过多，未创建临时网卡。请检查本地网络或其他 VPN。")
)

const (
	// The adapter MTU leaves room for proxy framing of forwarded UDP.
	proxyMTU = 1400
	// Each excluded server splits the capture into up to ~27 more routes,
	// and the shared route builder refuses more than 512 prefixes. Twelve
	// scattered servers fit with room for the host's own routes.
	maxProxyServers = 12
	maxHostAddrs    = 2
	proxyHostsTag   = "xdial-proxy-servers"
)

// proxyAddress is the adapter's own address and DNS when no gateway
// assigns them. DNS sent there is answered by the engine's hijack. The first
// pair not claimed by an existing route or a proxy server is used.
type proxyAddress struct{ local, dns netip.Addr }

var proxyAddresses = []proxyAddress{
	{netip.MustParseAddr("172.19.0.1"), netip.MustParseAddr("172.19.0.2")},
	{netip.MustParseAddr("10.199.0.1"), netip.MustParseAddr("10.199.0.2")},
	{netip.MustParseAddr("192.168.199.1"), netip.MustParseAddr("192.168.199.2")},
}

// proxySelection pins a scene that sends traffic to a line other than
// direct but has no AnyConnect line. It has no line or server, so no account
// slot or credential can apply.
func (c catalog) proxySelection() systemSelection {
	sc := c.scene(c.active)
	if sc.id == "" || sc.vpnID != "" || !sc.routed {
		return systemSelection{}
	}
	return systemSelection{revision: c.revision, scene: sc.id}
}

func proxyRequest(sel systemSelection) string {
	return fmt.Sprintf("%s%x", proxyMarker, sel.revision)
}

// proxySlot only identifies the reviewed request. No account is stored in it.
func proxySlot(sel systemSelection) string {
	sum := sha256.Sum256([]byte(editionName() + "\x00proxy\x00" + sel.scene))
	return hex.EncodeToString(sum[:])
}

func proxyPayload(slot, body string) error {
	body, _, err := splitPacketShare(body)
	if err != nil {
		return errChanged
	}
	digest := strings.TrimPrefix(body, proxyMarker)
	if !validSlot(slot) || !validSlot(digest) || strings.ToLower(digest) != digest {
		return errChanged
	}
	return nil
}

// proxyStatus maps a preparation failure to the worker's status vocabulary.
// Only an unresolvable server is transient, like an unreachable gateway.
func proxyStatus(e error) string {
	if e == nil {
		return ""
	}
	return e.Error()
}

// validProxyServer accepts IPv4 unicast addresses that a route can exclude.
// IPv6 servers are refused: the IPv6 capture has no per-server exclusion.
func validProxyServer(a netip.Addr) bool {
	return a.Is4() && a.IsGlobalUnicast() && a.As4()[0] != 0
}

func checkProxyServers(servers []netip.Addr) error {
	if len(servers) == 0 || len(servers) > maxProxyServers {
		return errProxyServers
	}
	for i, a := range servers {
		if !validProxyServer(a) || (i > 0 && servers[i-1].Compare(a) >= 0) {
			return errProxyServers
		}
	}
	return nil
}

// planProxy uses the first adapter address that the host and the servers
// leave free. Every server stays outside the capture.
func planProxy(servers []netip.Addr, existing []netip.Prefix) (systemPlan, error) {
	if err := checkProxyServers(servers); err != nil {
		return systemPlan{}, err
	}
	for _, a := range proxyAddresses {
		if p, err := planProxyAt(a, servers, existing); err == nil {
			return p, nil
		}
	}
	return systemPlan{}, errProxyPlan
}

// planProxyAt is shared by the worker and the service broker. It reuses the
// AnyConnect route builder with the servers in place of the gateway.
func planProxyAt(a proxyAddress, servers []netip.Addr, existing []netip.Prefix) (systemPlan, error) {
	if !slices.Contains(proxyAddresses, a) {
		return systemPlan{}, errProxyPlan
	}
	if err := checkProxyServers(servers); err != nil {
		return systemPlan{}, err
	}
	if slices.Contains(servers, a.local) || slices.Contains(servers, a.dns) {
		return systemPlan{}, errProxyPlan
	}
	s := &session.ConnSession{VPNAddress: a.local.String(), MTU: proxyMTU, DNS: []string{a.dns.String()}}
	p, err := planPeers(s, servers, existing, nil, true)
	if err != nil || len(p.dns) != 1 || p.dns[0] != a.dns || p.local != a.local {
		return systemPlan{}, errProxyPlan
	}
	for _, server := range servers {
		if p.allowed.Contains(server) {
			return systemPlan{}, errProxyPlan
		}
	}
	p.proxy, p.servers = true, slices.Clone(servers)
	return p, nil
}

// proxyEndpoints names every server the scoped profile can dial: hostnames
// still to resolve and numeric IPv4 addresses.
type proxyEndpoints struct {
	hosts    []string
	literals []netip.Addr
}

// packetEndpoints compiles the reviewed profile with the shared generator
// and reads the proxy servers from its outbounds, including members of line
// groups and anything a line's advanced options changed.
func packetEndpoints(raw string) (proxyEndpoints, error) {
	p, e := config.ParseRuntimeProfile([]byte(raw))
	if e != nil {
		return proxyEndpoints{}, errPacketScene
	}
	dir, e := os.MkdirTemp("", "xdial-endpoints-")
	if e != nil {
		return proxyEndpoints{}, errPacketRules
	}
	defer os.RemoveAll(dir)
	cfg, e := config.GenerateSingBoxAndroid(p, dir, []string{"192.0.2.53"})
	if e != nil {
		return proxyEndpoints{}, errPacketScene
	}
	return configEndpoints(cfg)
}

func configOutbounds(cfg []byte) (map[string]json.RawMessage, []map[string]any, error) {
	var doc map[string]json.RawMessage
	var outbounds []map[string]any
	if json.Unmarshal(cfg, &doc) != nil || json.Unmarshal(doc["outbounds"], &outbounds) != nil {
		return nil, nil, errPacketRules
	}
	// Endpoints (Tailscale, WireGuard) dial on their own and are refused.
	if raw, ok := doc["endpoints"]; ok {
		var endpoints []json.RawMessage
		if json.Unmarshal(raw, &endpoints) != nil || len(endpoints) != 0 {
			return nil, nil, errPacketScene
		}
	}
	return doc, outbounds, nil
}

func configEndpoints(cfg []byte) (proxyEndpoints, error) {
	_, outbounds, err := configOutbounds(cfg)
	if err != nil {
		return proxyEndpoints{}, err
	}
	var eps proxyEndpoints
	for _, ob := range outbounds {
		host, literal, ok, err := outboundServer(ob)
		switch {
		case err != nil:
			return proxyEndpoints{}, err
		case !ok:
		case literal.IsValid():
			if !slices.Contains(eps.literals, literal) {
				eps.literals = append(eps.literals, literal)
			}
		case !slices.Contains(eps.hosts, host):
			eps.hosts = append(eps.hosts, host)
		}
	}
	if len(eps.hosts)+len(eps.literals) == 0 {
		return proxyEndpoints{}, errProxyNone
	}
	return eps, nil
}

// outboundServer accepts only the outbound kinds a proxy-only scene can
// produce. Groups and direct never name a server; each proxy names exactly
// one, as an IPv4 literal or a hostname. Socket placement stays with the
// engine's uplink binding, so options that move a socket are refused.
func outboundServer(ob map[string]any) (host string, literal netip.Addr, ok bool, err error) {
	kind, _ := ob["type"].(string)
	raw, has := ob["server"]
	for _, key := range []string{"bind_interface", "inet4_bind_address", "inet6_bind_address", "routing_mark", "netns"} {
		if _, set := ob[key]; set {
			return "", netip.Addr{}, false, errPacketScene
		}
	}
	switch kind {
	case "direct", "block", "selector", "urltest":
		if has {
			return "", netip.Addr{}, false, errPacketScene
		}
		return "", netip.Addr{}, false, nil
	case "trojan", "shadowsocks", "vmess", "anytls":
	default:
		return "", netip.Addr{}, false, errPacketScene
	}
	server, _ := raw.(string)
	port, _ := ob["server_port"].(float64)
	if server == "" || port < 1 || port > 65535 {
		return "", netip.Addr{}, false, errPacketScene
	}
	if a, e := netip.ParseAddr(server); e == nil {
		if a = a.Unmap(); !validProxyServer(a) {
			return "", netip.Addr{}, false, errProxyServers
		}
		return "", a, true, nil
	}
	host = strings.ToLower(strings.TrimSuffix(server, "."))
	if strings.Contains(host, ":") || !validVPNServer(host) {
		return "", netip.Addr{}, false, errPacketScene
	}
	return host, netip.Addr{}, true, nil
}

// proxyPins is the single resolution the capture and the engine share: the
// exclusion list and the only addresses a proxy hostname may resolve to.
type proxyPins struct {
	hosts   map[string][]netip.Addr
	servers []netip.Addr
}

type proxyLookup func(ctx context.Context, network, host string) ([]netip.Addr, error)

// resolveProxyServers runs before any adapter or route exists, so it uses
// the original network. A name that cannot be resolved, or resolves to an
// address that cannot be excluded, stops the connection.
func resolveProxyServers(ctx context.Context, eps proxyEndpoints, lookup proxyLookup) (proxyPins, error) {
	pins := proxyPins{hosts: map[string][]netip.Addr{}}
	all := slices.Clone(eps.literals)
	for _, a := range eps.literals {
		if !validProxyServer(a) {
			return proxyPins{}, errProxyServers
		}
	}
	for _, host := range eps.hosts {
		if _, done := pins.hosts[host]; done {
			continue
		}
		lctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		addrs, e := lookup(lctx, "ip4", host)
		cancel()
		if e != nil || ctx.Err() != nil {
			return proxyPins{}, errProxyResolve
		}
		var keep []netip.Addr
		for _, a := range addrs {
			a = a.Unmap()
			if !a.Is4() {
				continue
			}
			if !validProxyServer(a) {
				return proxyPins{}, errProxyServers
			}
			if !slices.Contains(keep, a) && len(keep) < maxHostAddrs {
				keep = append(keep, a)
			}
		}
		if len(keep) == 0 {
			return proxyPins{}, errProxyResolve
		}
		pins.hosts[host] = keep
		all = append(all, keep...)
	}
	slices.SortFunc(all, netip.Addr.Compare)
	pins.servers = slices.Compact(all)
	if err := checkProxyServers(pins.servers); err != nil {
		return proxyPins{}, err
	}
	return pins, nil
}

// pinProxyServers binds every proxy hostname in the compiled engine
// configuration to the addresses the capture excludes. A server that was
// not resolved beforehand refuses the whole configuration.
func pinProxyServers(cfg string, pins proxyPins) (string, error) {
	doc, outbounds, err := configOutbounds([]byte(cfg))
	if err != nil {
		return "", err
	}
	used := map[string][]string{}
	hasLiteral := false
	for _, ob := range outbounds {
		host, literal, ok, err := outboundServer(ob)
		switch {
		case err != nil:
			return "", err
		case !ok:
			continue
		case literal.IsValid():
			if !slices.Contains(pins.servers, literal) {
				return "", errProxyServers
			}
			hasLiteral = true
			continue
		}
		addrs := pins.hosts[host]
		if len(addrs) == 0 {
			return "", errProxyResolve
		}
		for _, a := range addrs {
			if !slices.Contains(pins.servers, a) {
				return "", errProxyServers
			}
		}
		if _, done := used[host]; !done {
			for _, a := range addrs {
				used[host] = append(used[host], a.String())
			}
		}
		ob["domain_resolver"] = map[string]any{"server": proxyHostsTag, "strategy": "ipv4_only"}
	}
	if len(used) == 0 {
		if hasLiteral {
			return cfg, nil // no DNS overrides needed
		}
		return "", errProxyNone
	}
	var dns map[string]json.RawMessage
	var servers []map[string]any
	if json.Unmarshal(doc["dns"], &dns) != nil || json.Unmarshal(dns["servers"], &servers) != nil {
		return "", errPacketRules
	}
	for _, s := range servers {
		if s["tag"] == proxyHostsTag {
			return "", errPacketRules
		}
	}
	servers = append(servers, map[string]any{"type": "hosts", "tag": proxyHostsTag, "predefined": used, "memory_only": true})
	if dns["servers"], err = json.Marshal(servers); err != nil {
		return "", errPacketRules
	}
	if doc["dns"], err = json.Marshal(dns); err != nil {
		return "", errPacketRules
	}
	if doc["outbounds"], err = json.Marshal(outbounds); err != nil {
		return "", errPacketRules
	}
	out, err := json.Marshal(doc)
	return string(out), err
}
