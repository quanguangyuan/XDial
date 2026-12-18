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
		"10.8.0.53": "已接入", "10.8.0.2": "分配给本机", "10.8.0.1": "服务器", "10.8.1.53": "本次所选场景", "10.8.0.200": "范围不含", "10.8.0.104": "明确排除", "10.8.0.64": "已有的路由", "203.0.113.1": "私有 IPv4", "": "仅本地匹配", "10.8.0.5:80": "完整", "example.invalid": "完整", "::ffff:10.8.0.53": "完整", "10.8.0.0/24": "部分接入",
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

func TestSystemCoverageCIDR(t *testing.T) {
	p := coverageFixture(t, true)
	for _, tc := range []struct{ input, result, reason string }{
		{" 10.8.0.0/24 ", "部分接入 · 78 / 256", "网关范围外 128"},
		{"10.8.0.0/25", "部分接入 · 78 / 128", "网关明确排除 32"},
		{"10.8.0.64/27", "部分接入 · 16 / 32", "本机已有路由 16"},
		{"10.8.0.64/28", "未接入 · 0 / 16", "本机已有路由 16"},
		{"10.8.0.104/29", "未接入 · 0 / 8", "网关明确排除 8"},
		{"10.8.0.0/30", "部分接入 · 2 / 4", "隧道或网关端点 2"},
		{"10.8.0.32/27", "全部接入 · 32 / 32", "未测试连通性"},
		{"10.8.0.53/32", "全部接入 · 1 / 1", "未测试连通性"},
		{"10.0.0.0/8", "部分接入 · 78 / 16777216", "场景范围外 16776960"},
		{"10.8.1.0/24", "未接入 · 0 / 256", "场景范围外 256"},
	} {
		got := p.explainTarget(tc.input)
		if !strings.HasPrefix(got, tc.result) || !strings.Contains(got, tc.reason) || strings.Contains(got, "10.") {
			t.Error(tc.input, got)
		}
	}
	ordinary := coverageFixture(t, false)
	if got := ordinary.explainTarget("10.8.1.0/24"); !strings.Contains(got, "网关范围外 256") {
		t.Fatal(got)
	}
	// Every subnetwork of the fixture must agree with individual forwarding decisions.
	for step, bits := 256, 24; step > 0; step, bits = step/2, bits+1 {
		for start := 0; start < 256; start += step {
			ip := netip.AddrFrom4([4]byte{10, 8, 0, byte(start)})
			target := netip.PrefixFrom(ip, bits)
			var want uint64
			for i := 0; i < step; i++ {
				if p.allowed.Contains(ip) {
					want++
				}
				ip = ip.Next()
			}
			if got := countInPrefix(target, p.routes); got != want {
				t.Fatal(target, got, want)
			}
		}
	}
}

func TestSystemCIDRQueryValidation(t *testing.T) {
	p := coverageFixture(t, false)
	preview := sceneProgram{prefixes: privateRanges}
	for input, want := range map[string]string{
		"10.8.0.53/24": "起始地址", "10.0.0.0/7": "完全位于", "0.0.0.0/0": "完全位于", "172.0.0.0/11": "完全位于", "192.168.0.0/15": "完全位于", "203.0.113.0/24": "完全位于", "::ffff:10.8.0.0/120": "完整", "fd00::/8": "完整", "10.8.0.0/33": "完整", "10.8.0.0/255.255.255.0": "完整", "never.resolve.invalid/24": "完整",
	} {
		got := p.explainTarget(input)
		if !strings.Contains(got, want) || got != preview.explain(input) {
			t.Error(input, got)
		}
	}
}

func TestSystemCoverageMatchingRoutes(t *testing.T) {
	p := coverageFixture(t, true)
	for query, want := range map[string]string{
		"": p.routeList(), "10.8.0.53": "10.8.0.32/27", " 10.8.0.48/28 ": "10.8.0.32/27",
		"10.8.0.64/26": "10.8.0.80/28", "10.8.0.0/24": p.routeList(),
		"10.8.0.64": "没有匹配的接入路由。", "10.8.1.0/24": "没有匹配的接入路由。",
		"10.8.0.53/24": "", "example.invalid": "", "::ffff:10.8.0.53": "", "10.0.0.0/7": "",
	} {
		if got := p.matchingRoutes(query); got != want {
			t.Errorf("%s: got %q want %q", query, got, want)
		}
	}
}

func TestSystemCoverageExcludedRanges(t *testing.T) {
	p := coverageFixture(t, true)
	before := p.routeList()
	for input, want := range map[string]string{
		" 10.8.0.0/23 ": "场景范围外 · 256 个地址\r\n10.8.1.0/24\r\n\r\n网关范围外 · 128 个地址\r\n10.8.0.128/25\r\n\r\n网关明确排除 · 32 个地址\r\n10.8.0.96/27\r\n\r\n本机已有路由 · 16 个地址\r\n10.8.0.64/28\r\n\r\nVPN 服务器地址 · 10.8.0.1/32\r\n\r\n本机隧道地址 · 10.8.0.2/32",
		"10.8.0.104/29": "网关明确排除 · 8 个地址\r\n10.8.0.104/29",
		"10.8.0.64":     "本机已有路由 · 1 个地址\r\n10.8.0.64/32",
		"10.8.0.32/27":  "查询范围已全部接入。",
		"10.8.0.2":      "本机隧道地址 · 10.8.0.2/32",
		"10.8.0.53/24":  "", "example.invalid": "", "10.0.0.0/7": "", "203.0.113.5": "",
	} {
		if got := p.excludedRanges(input); got != want {
			t.Errorf("%s got %q want %q", input, got, want)
		}
	}
	if p.routeList() != before || !strings.Contains(p.excludedRanges(""), "输入私网") {
		t.Fatal("stale or mutated route list")
	}
	ordinary := coverageFixture(t, false)
	if got := ordinary.excludedRanges("10.8.1.0/24"); got != "网关范围外 · 256 个地址\r\n10.8.1.0/24" {
		t.Fatal(got)
	}
	for i := 0; i < 256; i++ {
		addr := netip.AddrFrom4([4]byte{10, 8, 0, byte(i)})
		want := map[scopeReason]string{0: "查询范围已全部接入", outsideInclude: "网关范围外", gatewayExcluded: "网关明确排除", existingRoute: "本机已有路由", tunnelAddress: "本机隧道地址", gatewayAddress: "VPN 服务器地址"}[p.excludedBy(addr)]
		if got := p.excludedRanges(addr.String()); want == "" || !strings.HasPrefix(got, want) {
			t.Fatal(i, got, want)
		}
	}
}

func TestSystemCoverageMultipleTargets(t *testing.T) {
	p := coverageFixture(t, true)
	before := p.routeList()
	for _, tc := range []struct{ input, routes, summary, cause, excluded string }{
		{"10.8.0.53， 10.8.0.32/28,10.8.0.35,10.8.0.53", "10.8.0.32/27", "全部接入 · 17 / 17", "未测试连通性", "查询范围已全部接入。"},
		{"10.8.0.80/28,10.8.0.64/27,10.8.0.53,10.8.0.64", "10.8.0.32/27\r\n10.8.0.80/28", "部分接入 · 17 / 33", "本机已有路由 16", "本机已有路由 · 16 个地址\r\n10.8.0.64/28"},
		{"10.8.0.104/29,10.8.0.96/29,10.8.0.64/28,10.8.0.65", "没有匹配的接入路由。", "未接入 · 0 / 32", "网关明确排除 16", "网关明确排除 · 16 个地址\r\n10.8.0.96/28\r\n\r\n本机已有路由 · 16 个地址\r\n10.8.0.64/28"},
		{"10.8.0.1,10.8.0.2,10.8.1.0/24,10.8.0.53", "10.8.0.32/27", "部分接入 · 1 / 259", "场景范围外 256", "场景范围外 · 256 个地址\r\n10.8.1.0/24\r\n\r\nVPN 服务器地址 · 10.8.0.1/32\r\n\r\n本机隧道地址 · 10.8.0.2/32"},
	} {
		if got := p.matchingRoutes(tc.input); got != tc.routes {
			t.Error(tc.input, got)
		}
		if got := p.explainTarget(tc.input); !strings.HasPrefix(got, tc.summary) || !strings.Contains(got, tc.cause) {
			t.Error(tc.input, got)
		}
		if got := p.excludedRanges(tc.input); got != tc.excluded {
			t.Error(tc.input, got)
		}
	}
	for _, bad := range []string{"10.8.0.53,", "10.8.0.53,10.8.0.1/24", "10.8.0.53,example.invalid", "10.8.0.53，192.0.2.1"} {
		if p.matchingRoutes(bad) != "" || p.excludedRanges(bad) != "" || !strings.Contains(p.explainTarget(bad), "第 2 项") {
			t.Fatal("invalid list retained a result", bad)
		}
	}
	repeated := strings.Repeat("10.8.0.53,", maxSceneTargets-1) + "10.8.0.53"
	if !strings.Contains(p.explainTarget(repeated), "1 / 1") || p.matchingRoutes(repeated+",10.8.0.2") != "" || p.routeList() != before {
		t.Fatal("count limit or route mutation")
	}
}
