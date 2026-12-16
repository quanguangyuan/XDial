package main

import (
	"net/netip"
	"strings"
	"testing"

	"sslcon/session"
)

func coverageFixture(t *testing.T, scoped bool) systemPlan {
	t.Helper()
	s := &session.ConnSession{MTU: 1399, VPNAddress: "10.8.0.2", DNS: []string{"10.8.0.53"}, SplitInclude: []string{"10.8.0.0/25", "10.8.0.0/26"}, SplitExclude: []string{"10.8.0.96/27", "10.8.0.112/28"}}
	var scope []netip.Prefix
	if scoped {
		scope = []netip.Prefix{netip.MustParsePrefix("10.8.0.0/24")}
	}
	existing := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("10.8.0.64/28"), netip.MustParsePrefix("10.8.0.104/29")}
	p, e := planSystemScope(s, netip.MustParseAddr("10.8.0.1"), existing, scope)
	if e != nil {
		t.Fatal(e)
	}
	return p
}

func TestSystemCoverage(t *testing.T) {
	p := coverageFixture(t, true)
	summary := p.coverageSummary()
	for _, want := range []string{"候选 256", "接入 78", "网关扣除 160", "本机已有路由 16", "端点 2"} {
		if !strings.Contains(summary, want) {
			t.Fatal(summary)
		}
	}
	if p.coverage.mode() != "场景网段" || strings.Contains(summary, "10.8.") {
		t.Fatal("wrong mode or raw address in totals")
	}
	list := strings.Split(p.routeList(), "\r\n")
	if len(list) != len(p.routes) {
		t.Fatal("route list truncated")
	}
	for i, text := range list {
		if text != p.routes[i].String() {
			t.Fatal("unexpected route")
		}
	}
	for input, want := range map[string]string{
		"10.8.0.53": "已接入", "10.8.0.2": "分配给本机", "10.8.0.1": "服务器", "10.8.1.53": "当前场景", "10.8.0.200": "范围不含", "10.8.0.104": "明确排除", "10.8.0.64": "已有的路由", "203.0.113.1": "私有 IPv4", "": "仅本地匹配", "10.8.0.5:80": "完整", "example.invalid": "完整", "::ffff:10.8.0.53": "完整", "10.8.0.0/24": "完整",
	} {
		if got := p.explainTarget(input); !strings.Contains(got, want) {
			t.Fatal(input, got)
		}
	}
	for i := 0; i < 256; i++ {
		ip := netip.AddrFrom4([4]byte{10, 8, 0, byte(i)})
		got := p.explainTarget(ip.String())
		if strings.HasPrefix(got, "已接入") != p.allowed.Contains(ip) {
			t.Fatal("query and forwarding disagree", i)
		}
		for _, r := range p.routes {
			if r.Contains(ip) && !strings.Contains(got, r.String()) {
				t.Fatal("wrong installed prefix", i)
			}
		}
	}
	ordinary := coverageFixture(t, false)
	if ordinary.coverage.mode() != "网关范围" || !strings.Contains(ordinary.explainTarget("10.8.1.53"), "范围不含") || ipv4Count(ordinary.coverage.candidate) != 17891328 {
		t.Fatal("gateway scope")
	}
}
