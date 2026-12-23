package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	singjson "github.com/sagernet/sing/common/json"
)

func proxyFixture() *config.Profile {
	return &config.Profile{ActiveScenarioID: "proxy",
		Lines: []config.Line{
			{ID: "one", Name: "vpn", Type: config.LineTypeVPN, Enabled: true, VPNServer: "private.example.invalid"},
			{ID: "tj", Name: "tj", Type: config.LineTypeTrojan, Enabled: true, TrojanServer: "tj.example.invalid", TrojanPort: 443, TrojanPassword: "synthetic-only"},
			{ID: "ss", Name: "ss", Type: config.LineTypeShadowsocks, Enabled: true, SSServer: "203.0.113.7", SSPort: 8388, SSMethod: "aes-128-gcm", SSPass: "synthetic-only"},
			{ID: "vm", Name: "vm", Type: config.LineTypeVMess, Enabled: true, VMessServer: "unused.example.invalid", VMessPort: 443, VMessUUID: "b831381d-6324-4d53-ad4f-8cda48b30811"},
			{ID: "auto", Name: "auto", Type: config.LineTypeURLTest, Enabled: true, GroupMembers: []string{"tj", "ss"}},
			{ID: "at", Name: "at", Type: config.LineTypeAnyTLS, Enabled: true, AnyTLSServer: "at.example.invalid", AnyTLSPort: 443, AnyTLSPassword: "synthetic-only"},
			{ID: "vm2", Name: "vm2", Type: config.LineTypeVMess, Enabled: true, VMessServer: "198.51.100.20", VMessPort: 443, VMessUUID: "b831381d-6324-4d53-ad4f-8cda48b30811"},
			{ID: "pick", Name: "pick", Type: config.LineTypeSelector, Enabled: true, GroupMembers: []string{"at", "vm2", "direct"}, GroupDefault: "at"},
		},
		RuleSets: []config.RuleSet{
			{ID: "lan", Name: "lan", Enabled: true, Type: config.RuleSetTypeManual, CIDRs: []string{"10.0.0.0/8"}},
			{ID: "sites", Name: "sites", Enabled: true, Type: config.RuleSetTypeManual, Domains: []string{"example.org"}},
		},
		Scenarios: []config.Scenario{
			{ID: "proxy", Name: "proxy", DefaultLineID: "auto", Bindings: []config.RuleBinding{{RuleSetID: "lan", LineID: "direct"}, {RuleSetID: "sites", LineID: "pick"}}},
			{ID: "plain", Name: "plain", DefaultLineID: "direct", Bindings: []config.RuleBinding{{RuleSetID: "lan", LineID: "direct"}}},
			{ID: "mixed", Name: "mixed", DefaultLineID: "tj", Bindings: []config.RuleBinding{{RuleSetID: "lan", LineID: "one"}}},
		}}
}

func proxyLibrary(t *testing.T, p *config.Profile, scene string) (string, catalog) {
	t.Helper()
	p.ActiveScenarioID = scene
	lib, e := config.NewProfileLibrary(string(editJSON(p)))
	if e != nil {
		t.Fatal(e)
	}
	c, e := projectLibrary(lib)
	if e != nil {
		t.Fatal(e)
	}
	return lib, c
}

func TestProxySceneReview(t *testing.T) {
	lib, c := proxyLibrary(t, proxyFixture(), "proxy")
	sel := c.proxySelection()
	if sel.scene != "proxy" || sel.line != "" || sel.server != "" || c.systemSelection(false).server != "" {
		t.Fatalf("proxy-only scene selection: %+v", sel)
	}
	slot, body := proxySlot(sel), proxyRequest(sel)
	req := "@" + slot + "\n" + body
	rec, e := encodeGateway(req)
	if e != nil {
		t.Fatal(e)
	}
	if v, e := rec.decode(); e != nil || v != req {
		t.Fatal("record", e)
	}
	if host, scope, internet, e := dialGateway(slot, body); e != nil || host != "" || scope != nil || !internet {
		t.Fatal("proxy request must carry no gateway", host, scope, internet, e)
	}
	raw, e := reviewedPacket(lib, slot, body)
	if e != nil {
		t.Fatal(e)
	}
	got, e := config.ParseRuntimeProfile([]byte(raw))
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{"tj", "ss", "auto", "at", "vm2", "pick"} {
		if got.FindLine(id) == nil {
			t.Fatal("scene line missing:", id)
		}
	}
	if got.FindLine("one") != nil || got.FindLine("vm") != nil || got.ActiveVPNLine() != nil {
		t.Fatal("unrelated or VPN line compiled into a proxy-only scene")
	}
	eps, e := packetEndpoints(raw)
	slices.Sort(eps.hosts)
	slices.SortFunc(eps.literals, netip.Addr.Compare)
	if e != nil || !slices.Equal(eps.hosts, []string{"at.example.invalid", "tj.example.invalid"}) || !slices.Equal(eps.literals, proxyServers("198.51.100.20", "203.0.113.7")) {
		t.Fatalf("endpoints %+v %v", eps, e)
	}
	// The shared generator's own output pins cleanly: every proxy outbound
	// it emits for the scene is a kind the exclusion understands.
	pins, e := resolveProxyServers(context.Background(), eps, func(_ context.Context, _, host string) ([]netip.Addr, error) {
		return map[string][]netip.Addr{"at.example.invalid": proxyServers("192.0.2.80"), "tj.example.invalid": proxyServers("192.0.2.81")}[host], nil
	})
	if e != nil {
		t.Fatal(e)
	}
	gen, e := config.GenerateSingBoxAndroid(got, t.TempDir(), []string{"192.0.2.53"})
	if e != nil {
		t.Fatal(e)
	}
	pinned, e := pinProxyServers(string(gen), pins)
	if e != nil || strings.Count(pinned, `"server":"`+proxyHostsTag+`"`) != 2 || strings.Contains(pinned, `"type":"vpn"`) {
		t.Fatal("generated config did not pin", e)
	}

	// The review is bound to the slot, the library revision and the marker.
	if _, e = reviewedPacket(lib, strings.Repeat("0", 64), body); e != errChanged {
		t.Fatal("slot changed", e)
	}
	if _, e = reviewedPacket(lib, accountSlot(editionName(), sel), body); e != errChanged {
		t.Fatal("account slot accepted for a proxy request", e)
	}
	moved := sel
	moved.revision[0] ^= 1
	if _, e = reviewedPacket(lib, slot, proxyRequest(moved)); e != errChanged {
		t.Fatal("revision changed", e)
	}
	if _, e = reviewedPacket(lib, slot, packetRequest(sel)); e == nil {
		t.Fatal("VPN marker accepted without a VPN line")
	}
	withServer := sel
	withServer.server = "private.example.invalid"
	if _, e = packetProfile(lib, withServer); e != errChanged {
		t.Fatal("proxy selection with a gateway accepted", e)
	}
	for _, bad := range []string{strings.ToUpper(body), proxyMarker + "00", proxyMarker} {
		if _, _, _, e = dialGateway(slot, bad); e == nil {
			t.Fatal("malformed proxy request accepted", bad)
		}
	}
	if _, _, _, e = dialGateway("short", body); e == nil {
		t.Fatal("malformed slot accepted")
	}
}

func TestProxySceneKinds(t *testing.T) {
	// A direct-only scene still needs no connection at all.
	_, c := proxyLibrary(t, proxyFixture(), "plain")
	if c.scene("plain").routed || c.proxySelection() != (systemSelection{}) {
		t.Fatal("direct-only scene offered a connection")
	}
	// A scene with both VPN and proxies stays on the reviewed VPN path.
	lib, c := proxyLibrary(t, proxyFixture(), "mixed")
	if c.proxySelection() != (systemSelection{}) {
		t.Fatal("scene with a VPN line treated as proxy-only")
	}
	sel := c.systemSelection(false)
	if sel.line != "one" {
		t.Fatalf("mixed selection %+v", sel)
	}
	raw, e := reviewedPacket(lib, accountSlot(editionName(), sel), packetRequest(sel))
	if e != nil {
		t.Fatal(e)
	}
	if got, _ := config.ParseRuntimeProfile([]byte(raw)); got == nil || got.FindLine("one") == nil || got.FindLine("tj") == nil {
		t.Fatal("mixed scene lost a line")
	}
	if _, e = packetProfile(lib, systemSelection{revision: c.revision, scene: "mixed"}); e != errChanged {
		t.Fatal("proxy selection accepted for a VPN scene", e)
	}

	// Tailscale, insecure lines and application rules remain refused.
	for name, edit := range map[string]func(*config.Profile){
		"tailscale": func(p *config.Profile) {
			p.Lines = append(p.Lines, config.Line{ID: "ts", Name: "ts", Type: config.LineTypeTailscale, Enabled: true})
			p.Scenarios[0].Bindings = append(p.Scenarios[0].Bindings, config.RuleBinding{RuleSetID: "sites", LineID: "ts"})
		},
		"insecure": func(p *config.Profile) { p.Lines[1].AllowInsecure = true },
		"application": func(p *config.Profile) {
			p.RuleSets = append(p.RuleSets, config.RuleSet{ID: "apps", Name: "apps", Enabled: true, Type: config.RuleSetTypeApplication, Processes: []string{"chrome.exe"}})
			p.Scenarios[0].Bindings = append(p.Scenarios[0].Bindings, config.RuleBinding{RuleSetID: "apps", LineID: "tj"})
		},
		"disabled VPN": func(p *config.Profile) {
			p.Lines[0].Enabled = false
			p.Scenarios[0].Bindings = append(p.Scenarios[0].Bindings, config.RuleBinding{RuleSetID: "lan", LineID: "one"})
		},
	} {
		p := proxyFixture()
		edit(p)
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		lib, err := config.NewProfileLibrary(string(raw))
		if err != nil {
			t.Fatal(name, err)
		}
		c, err := projectLibrary(lib)
		if err != nil {
			t.Fatal(name, err)
		}
		sel := c.proxySelection()
		if sel.scene == "" {
			t.Fatal(name, "lost the proxy-only selection")
		}
		want := errPacketScene
		if name == "tailscale" {
			want = errPacketTailscale
		}
		if _, err = packetProfile(lib, sel); err != want {
			t.Fatal(name, "accepted", err)
		}
	}
}

func proxyServers(s ...string) []netip.Addr {
	var out []netip.Addr
	for _, v := range s {
		out = append(out, netip.MustParseAddr(v))
	}
	return out
}

func TestProxyPlanExcludesServers(t *testing.T) {
	servers := proxyServers("1.2.3.4", "8.8.4.4", "203.0.113.7")
	existing := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("192.168.1.0/24"), netip.MustParsePrefix("192.168.1.1/32")}
	p, e := planProxy(servers, existing)
	if e != nil {
		t.Fatal(e)
	}
	if !p.proxy || p.local != proxyAddresses[0].local || !slices.Equal(p.dns, []netip.Addr{proxyAddresses[0].dns}) || p.mtu != proxyMTU {
		t.Fatalf("plan %v %v %d", p.local, p.dns, p.mtu)
	}
	for _, s := range servers {
		if p.allowed.Contains(s) || slices.ContainsFunc(p.routes, func(r netip.Prefix) bool { return r.Contains(s) }) {
			t.Fatal("proxy server captured:", s)
		}
	}
	for _, a := range []string{"8.8.8.8", "1.2.3.5", "10.1.2.3", "172.19.0.2"} {
		if !p.allowed.Contains(netip.MustParseAddr(a)) {
			t.Fatal("expected capture of", a)
		}
	}
	for _, a := range []string{"192.168.1.20", "127.0.0.1", "169.254.1.1", "224.0.0.1", "172.19.0.1"} {
		if p.allowed.Contains(netip.MustParseAddr(a)) {
			t.Fatal("captured local or reserved", a)
		}
	}
	// A route on the host or a server on the adapter address moves the
	// adapter to the next fixed address.
	busy := append(slices.Clone(existing), netip.MustParsePrefix("172.16.0.0/12"))
	if p, e = planProxy(servers, busy); e != nil || p.local != proxyAddresses[1].local {
		t.Fatal("route conflict", p.local, e)
	}
	if p, e = planProxy(proxyServers("1.2.3.4", "172.19.0.2"), existing); e != nil || p.local != proxyAddresses[1].local || p.allowed.Contains(netip.MustParseAddr("172.19.0.2")) {
		t.Fatal("server on the adapter DNS", p.local, e)
	}
	all := append(slices.Clone(existing), netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16"))
	if _, e = planProxy(servers, all); e != errProxyPlan {
		t.Fatal("plan without a free adapter address", e)
	}
	if _, e = planProxyAt(proxyAddress{netip.MustParseAddr("10.0.0.1"), netip.MustParseAddr("10.0.0.2")}, servers, existing); e != errProxyPlan {
		t.Fatal("arbitrary adapter address accepted", e)
	}
	for name, bad := range map[string][]netip.Addr{
		"empty":     nil,
		"unsorted":  proxyServers("8.8.4.4", "1.2.3.4"),
		"duplicate": proxyServers("1.2.3.4", "1.2.3.4"),
		"ipv6":      proxyServers("2001:db8::1"),
		"loopback":  proxyServers("127.0.0.1"),
		"this":      proxyServers("0.1.2.3"),
		"multicast": proxyServers("224.0.0.9"),
		"broadcast": proxyServers("255.255.255.255"),
		"linklocal": proxyServers("169.254.0.9"),
	} {
		if _, e = planProxy(bad, existing); e != errProxyServers {
			t.Fatal(name, "accepted", e)
		}
	}
	// The largest accepted set still fits the route builder.
	var many []netip.Addr
	for i := range maxProxyServers {
		many = append(many, netip.AddrFrom4([4]byte{byte(11 + i*5), byte(i * 37), byte(i * 11), byte(1 + i)}))
	}
	slices.SortFunc(many, netip.Addr.Compare)
	if p, e = planProxy(many, existing); e != nil || len(p.routes) > 512 {
		t.Fatal("maximum server set", e, len(p.routes))
	}
	if _, e = planProxy(append(many, netip.MustParseAddr("223.1.1.1")), existing); e != errProxyServers {
		t.Fatal("too many servers", e)
	}
}

func TestProxyLeaseFacts(t *testing.T) {
	servers := proxyServers("1.2.3.4", "93.184.216.34")
	existing := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("192.168.1.0/24")}
	p, e := planProxy(servers, existing)
	if e != nil {
		t.Fatal(e)
	}
	p.v6 = true
	f := newProxyFacts(p)
	b, _ := json.Marshal(f)
	got, e := checkFacts(b, existing)
	if e != nil || !got.proxy || !got.v6 || planDigest(got) != planDigest(p) {
		t.Fatal("proxy lease disagreement", e)
	}
	for _, s := range servers {
		if got.allowed.Contains(s) {
			t.Fatal("broker captured a proxy server", s)
		}
	}
	// The broker re-plans against its own view of the host routes.
	if _, e = checkFacts(b, append(slices.Clone(existing), netip.MustParsePrefix("8.8.8.0/24"))); e == nil {
		t.Fatal("changed host routes accepted")
	}
	for name, edit := range map[string]func(*leaseFacts){
		"no session":     func(f *leaseFacts) { f.Session = "" },
		"unknown":        func(f *leaseFacts) { f.Session = "none" },
		"as anyconnect":  func(f *leaseFacts) { f.Session = leaseAnyConnect },
		"gateway":        func(f *leaseFacts) { f.Gateway = netip.MustParseAddr("192.0.2.10") },
		"no servers":     func(f *leaseFacts) { f.Servers = nil },
		"dropped server": func(f *leaseFacts) { f.Servers = f.Servers[:1] },
		"other server":   func(f *leaseFacts) { f.Servers = proxyServers("1.2.3.4", "93.184.216.35") },
		"uncaptured":     func(f *leaseFacts) { f.Servers = proxyServers("1.2.3.4", "93.184.216.34", "203.0.113.7") },
		"unsorted":       func(f *leaseFacts) { f.Servers = proxyServers("93.184.216.34", "1.2.3.4") },
		"ipv6 server":    func(f *leaseFacts) { f.Servers = proxyServers("1.2.3.4", "2001:db8::1") },
		"scope":          func(f *leaseFacts) { f.Scope = []netip.Prefix{} },
		"include":        func(f *leaseFacts) { f.Include = []string{"10.0.0.0/8"} },
		"exclude":        func(f *leaseFacts) { f.Exclude = []string{} },
		"mtu":            func(f *leaseFacts) { f.MTU = 1500 },
		"local":          func(f *leaseFacts) { f.Local = "10.0.0.5" },
		"dns":            func(f *leaseFacts) { f.DNS = []string{"172.19.0.2", "172.19.0.3"} },
		"other dns":      func(f *leaseFacts) { f.DNS = []string{"10.199.0.2"} },
		"private only":   func(f *leaseFacts) { f.Internet, f.IPv6 = false, false },
		"no ipv6":        func(f *leaseFacts) { f.IPv6 = false },
		"digest":         func(f *leaseFacts) { f.Digest[0] ^= 1 },
	} {
		bad := f
		bad.Servers = slices.Clone(f.Servers)
		edit(&bad)
		data, _ := json.Marshal(bad)
		if _, e := checkFacts(data, existing); e == nil {
			t.Fatal(name, "accepted")
		}
	}
	// A plan built for one variant never validates as the other.
	q := p
	q.proxy = false
	if planDigest(q) == planDigest(p) {
		t.Fatal("digest ignores the session variant")
	}
	// The AnyConnect variant refuses proxy servers and an absent session.
	vf, _ := leaseFixture(t)
	vf.Servers = servers
	data, _ := json.Marshal(vf)
	if _, e = checkFacts(data, nil); e == nil {
		t.Fatal("AnyConnect lease with proxy servers accepted")
	}
	vf, _ = leaseFixture(t)
	vf.Session = ""
	data, _ = json.Marshal(vf)
	if _, e = checkFacts(data, nil); e == nil {
		t.Fatal("lease without a session variant accepted")
	}
}

const proxyConfigFixture = `{
	"dns": {"servers": [{"type": "udp", "tag": "xdial-public-dns", "server": "192.0.2.53"}]},
	"outbounds": [
		{"type": "direct", "tag": "direct"},
		{"type": "trojan", "tag": "a", "server": "TJ.example.invalid.", "server_port": 443, "password": "synthetic-only", "tls": {"enabled": true, "server_name": "tj.example.invalid"}},
		{"type": "shadowsocks", "tag": "b", "server": "203.0.113.7", "server_port": 8388, "method": "aes-128-gcm", "password": "synthetic-only"},
		{"type": "vmess", "tag": "c", "server": "tj.example.invalid", "server_port": 443, "uuid": "b831381d-6324-4d53-ad4f-8cda48b30811"},
		{"type": "urltest", "tag": "auto", "outbounds": ["a", "b", "c"]},
		{"type": "selector", "tag": "pick", "outbounds": ["auto", "direct"]}
	],
	"route": {"final": "pick", "default_domain_resolver": "xdial-public-dns"}
}`

func TestProxyServerPins(t *testing.T) {
	eps, e := configEndpoints([]byte(proxyConfigFixture))
	if e != nil || !slices.Equal(eps.hosts, []string{"tj.example.invalid"}) || !slices.Equal(eps.literals, proxyServers("203.0.113.7")) {
		t.Fatalf("endpoints %+v %v", eps, e)
	}
	var asked []string
	lookup := func(answers map[string][]netip.Addr, fail error) proxyLookup {
		return func(_ context.Context, network, host string) ([]netip.Addr, error) {
			asked = append(asked, network+" "+host)
			return answers[host], fail
		}
	}
	answers := map[string][]netip.Addr{"tj.example.invalid": proxyServers("8.8.4.4", "::ffff:1.2.3.4", "8.8.4.4", "2001:db8::1", "9.9.9.9", "9.9.9.10", "9.9.9.11")}
	pins, e := resolveProxyServers(context.Background(), eps, lookup(answers, nil))
	if e != nil {
		t.Fatal(e)
	}
	if !slices.Equal(asked, []string{"ip4 tj.example.invalid"}) {
		t.Fatal("expected one IPv4 lookup per host", asked)
	}
	if want := proxyServers("1.2.3.4", "8.8.4.4", "203.0.113.7"); !slices.Equal(pins.hosts["tj.example.invalid"], proxyServers("8.8.4.4", "1.2.3.4")) || !slices.Equal(pins.servers, want) {
		t.Fatalf("pins %v %v", pins.hosts, pins.servers)
	}
	for name, tc := range map[string]struct {
		answers map[string][]netip.Addr
		fail    error
		want    error
	}{
		"lookup failure": {nil, errors.New("offline"), errProxyResolve},
		"no address":     {map[string][]netip.Addr{}, nil, errProxyResolve},
		"ipv6 only":      {map[string][]netip.Addr{"tj.example.invalid": proxyServers("2001:db8::1")}, nil, errProxyResolve},
		"loopback":       {map[string][]netip.Addr{"tj.example.invalid": proxyServers("8.8.4.4", "127.0.0.1")}, nil, errProxyServers},
		"unspecified":    {map[string][]netip.Addr{"tj.example.invalid": proxyServers("0.0.0.0")}, nil, errProxyServers},
	} {
		if _, e := resolveProxyServers(context.Background(), eps, lookup(tc.answers, tc.fail)); e != tc.want {
			t.Fatal(name, e)
		}
	}

	cfg, e := pinProxyServers(proxyConfigFixture, pins)
	if e != nil {
		t.Fatal(e)
	}
	var doc struct {
		DNS struct {
			Servers []map[string]any
		}
		Outbounds []map[string]any
	}
	if e = json.Unmarshal([]byte(cfg), &doc); e != nil {
		t.Fatal(e)
	}
	hosts := doc.DNS.Servers[len(doc.DNS.Servers)-1]
	if hosts["type"] != "hosts" || hosts["tag"] != proxyHostsTag || hosts["memory_only"] != true || fmt.Sprint(hosts["predefined"]) != "map[tj.example.invalid:[8.8.4.4 1.2.3.4]]" {
		t.Fatalf("hosts server %v", hosts)
	}
	for _, ob := range doc.Outbounds {
		_, pinned := ob["domain_resolver"]
		if want := ob["tag"] == "a" || ob["tag"] == "c"; pinned != want {
			t.Fatal("domain resolver on", ob["tag"], pinned)
		}
	}
	// The pinned configuration must remain valid for the engine.
	if _, e = singjson.UnmarshalExtendedContext[option.Options](include.Context(context.Background()), []byte(cfg)); e != nil {
		t.Fatal("pinned config rejected by sing-box:", e)
	}

	// Anything the resolution did not cover refuses the configuration.
	for name, tc := range map[string]struct {
		from, to string
		want     error
	}{
		"new host":      {`"server": "tj.example.invalid", "server_port": 443, "uuid"`, `"server": "new.example.invalid", "server_port": 443, "uuid"`, errProxyResolve},
		"new literal":   {`"203.0.113.7"`, `"203.0.113.8"`, errProxyServers},
		"ipv6 literal":  {`"203.0.113.7"`, `"2001:db8::7"`, errProxyServers},
		"vpn outbound":  {`{"type": "direct", "tag": "direct"}`, `{"type": "direct", "tag": "direct"}, {"type": "vpn", "tag": "vpn"}`, errPacketScene},
		"other proxy":   {`"type": "shadowsocks"`, `"type": "socks"`, errPacketScene},
		"bound socket":  {`"tag": "b",`, `"tag": "b", "bind_interface": "XDial",`, errPacketScene},
		"group server":  {`"tag": "auto",`, `"tag": "auto", "server": "1.2.3.4",`, errPacketScene},
		"no port":       {`"server_port": 8388,`, ``, errPacketScene},
		"bad host":      {`"TJ.example.invalid."`, `"tj.example.invalid:443"`, errPacketScene},
		"endpoint":      {`"outbounds": [`, `"endpoints": [{"type": "tailscale", "tag": "ts"}], "outbounds": [`, errPacketScene},
		"tag collision": {`"tag": "xdial-public-dns"`, `"tag": "` + proxyHostsTag + `"`, errPacketRules},
	} {
		bad := strings.Replace(proxyConfigFixture, tc.from, tc.to, 1)
		if bad == proxyConfigFixture {
			t.Fatal(name, "fixture unchanged")
		}
		if _, e := pinProxyServers(bad, pins); e != tc.want {
			t.Fatal(name, e)
		}
	}
	if _, e = pinProxyServers(proxyConfigFixture, proxyPins{servers: pins.servers}); e != errProxyResolve {
		t.Fatal("unresolved host accepted", e)
	}
}

func TestProxyStatusRetry(t *testing.T) {
	if proxyStatus(nil) != "" || proxyStatus(errProxyResolve) != errProxyResolve.Error() {
		t.Fatal("status mapping")
	}
}

// A proxy-only request carries the reviewed SOCKS5 port the same way a VPN
// request does, and a malformed port still rejects the whole request.
func TestProxySceneSOCKSShare(t *testing.T) {
	lib, c := proxyLibrary(t, proxyFixture(), "proxy")
	sel := c.proxySelection()
	slot := proxySlot(sel)
	body := withShare(proxyRequest(sel), 5181)
	if _, port, e := splitPacketShare(body); e != nil || port != 5181 {
		t.Fatal("split", port, e)
	}
	if host, _, internet, e := dialGateway(slot, body); e != nil || host != "" || !internet {
		t.Fatal("gateway", host, e)
	}
	if _, e := reviewedPacket(lib, slot, body); e != nil {
		t.Fatal("review", e)
	}
	bad := proxyRequest(sel) + socksShareMarker + "80"
	if _, _, _, e := dialGateway(slot, bad); e == nil {
		t.Fatal("privileged port accepted")
	}
	if _, e := reviewedPacket(lib, slot, bad); e != errChanged {
		t.Fatal("bad port reviewed", e)
	}
	if withShare(proxyRequest(sel), 0) != proxyRequest(sel) {
		t.Fatal("share off changed the request")
	}
}

func TestPinLiteralOnly(t *testing.T) {
	const cfg = "{\"outbounds\":[{\"type\":\"direct\"},{\"type\":\"shadowsocks\",\"server\":\"203.0.113.7\",\"server_port\":8388}]}"
	pins := proxyPins{servers: []netip.Addr{netip.MustParseAddr("203.0.113.7")}}
	if got, e := pinProxyServers(cfg, pins); e != nil || got != cfg {
		t.Fatal(got, e)
	}
	if _, e := pinProxyServers(cfg, proxyPins{}); e != errProxyServers {
		t.Fatal(e)
	}
	if _, e := pinProxyServers("{\"outbounds\":[{\"type\":\"direct\"}]}", pins); e != errProxyNone {
		t.Fatal(e)
	}
}
