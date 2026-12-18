package main

import (
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
	"sslcon/session"
)

func TestSystemSceneOrder(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		for _, invert := range []bool{false, true} {
			p := scopedFixture()
			p.RuleSets[0].Invert = invert
			if reverse {
				slices.Reverse(p.Scenarios[0].Bindings)
			}
			scope, err := sceneVPNPrefixes(p)
			if err != nil {
				t.Fatal(err)
			}
			for _, address := range []string{"10.0.0.0", "10.1.1.255", "10.1.2.0", "10.1.2.255", "10.1.3.0", "10.255.255.255", "172.16.0.0", "192.168.255.255", "203.0.113.1"} {
				ip := netip.MustParseAddr(address)
				want := ip.IsPrivate() && (strings.HasPrefix(address, "10.") == invert || reverse && strings.HasPrefix(address, "10.1.2."))
				if slices.ContainsFunc(scope, func(p netip.Prefix) bool { return p.Contains(ip) }) != want {
					t.Fatal(reverse, invert, address, scope)
				}
			}
		}
	}
}

func TestSystemSceneIntersection(t *testing.T) {
	p := scopedFixture()
	sc := &p.Scenarios[0]
	sc.DefaultLineID = "direct"
	sc.Bindings = sc.Bindings[1:]
	raw, _ := json.Marshal(p)
	lib, e := config.NewProfileLibrary(string(raw))
	if e != nil {
		t.Fatal(e)
	}
	c, e := projectLibrary(lib)
	if e != nil {
		t.Fatal(e)
	}
	sel := c.systemSelection(false)
	scope, e := sel.sceneScope(c, lib)
	if e != nil || len(scope) != 1 || scope[0].String() != "10.1.2.0/24" {
		t.Fatal(e, scope)
	}
	if _, e = sel.sceneScope(c, lib+" "); e != errChanged {
		t.Fatal("stale selection")
	}
	sel.temporary = true
	if _, e = sel.sceneScope(c, lib); e != errChanged {
		t.Fatal("temporary selection")
	}
	s := &session.ConnSession{VPNAddress: "10.2.0.1", MTU: 1350, SplitInclude: []string{"10.1.2.0/25", "10.1.3.0/24"}, SplitExclude: []string{"10.1.2.64/26"}, DNS: []string{"10.1.3.53", "10.1.2.53"}}
	gateway := netip.MustParseAddr("10.1.2.1")
	existing := []netip.Prefix{netip.MustParsePrefix("10.1.2.32/28")}
	plan, e := planSystemScope(s, gateway, existing, scope)
	if e != nil || len(plan.dns) != 1 || plan.dns[0].String() != "10.1.2.53" {
		t.Fatal(e, plan.dns)
	}
	for i := 0; i < 256; i++ {
		ip := netip.AddrFrom4([4]byte{10, 1, 2, byte(i)})
		if plan.allowed.Contains(ip) != (i != 1 && i < 64 && (i < 32 || i >= 48)) {
			t.Fatal(i)
		}
	}
	s.DNS = s.DNS[:1]
	if _, e = planSystemScope(s, gateway, existing, scope); !errors.Is(e, errSystemDNS) {
		t.Fatal("external DNS fallback", e)
	}
	s.SplitInclude = s.SplitInclude[1:]
	if _, e = planSystemScope(s, gateway, existing, scope); !errors.Is(e, errSystemScope) {
		t.Fatal("empty intersection broadened", e)
	}
	if _, e = planSystemScope(s, gateway, existing, []netip.Prefix{}); !errors.Is(e, errSystemScope) {
		t.Fatal("empty scope broadened", e)
	}
}

func TestSystemSceneRefuse(t *testing.T) {
	p := scopedFixture()
	p.RuleSets[0].CIDRs = []string{"0.0.0.0/0"}
	if _, e := sceneVPNPrefixes(p); e != errSceneEmpty {
		t.Fatal(e)
	}
	p.RuleSets[0].Domains = []string{"example.invalid"}
	if _, e := sceneVPNPrefixes(p); e != errSceneUnsupported {
		t.Fatal(e)
	}
	p.RuleSets[0].CIDRs = make([]string, maxScenePrefixes+1)
	if _, e := sceneVPNPrefixes(p); e != errSceneLimit {
		t.Fatal(e)
	}
}

func TestSystemSceneRecord(t *testing.T) {
	const host = "gateway.example.test"
	const scope = "10.1.2.0/24\n172.16.0.0/12"
	payload := host + "\n" + scope
	b, e := encodeGateway(payload)
	if e != nil {
		t.Fatal(e)
	}
	got, e := b.decode()
	if e != nil || got != payload {
		t.Fatal(e)
	}
	h, r, e := parseGateway(got)
	if e != nil || h != host || len(r) != 2 || systemSignalID("nonce", payload) == systemSignalID("nonce", host) {
		t.Fatal("scope lost")
	}
	for _, bad := range []string{"", "::/0", "0.0.0.0/0", "8.8.8.8/32", "10.0.0.1/8", "10.0.0.0/7", scope + "\n", scope + "\n10.1.2.1/32", "10.0.0.0/9\n10.128.0.0/9"} {
		if _, e := encodeGateway(host + "\n" + bad); e == nil {
			t.Fatal("invalid scope", bad)
		}
	}
}
