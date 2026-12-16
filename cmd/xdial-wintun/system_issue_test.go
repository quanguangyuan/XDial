package main

import (
	"errors"
	"net/netip"
	"strings"
	"testing"

	"sslcon/session"
)

func TestSystemEmptyRouteReasons(t *testing.T) {
	prefix := netip.MustParsePrefix
	for _, tc := range []struct {
		scope, include, exclude, existing string
		want                              scopeReason
		hint                              string
	}{
		{"10.0.1.0/24", "10.0.2.0/24", "", "", outsideInclude, "F6"},
		{"10.0.1.0/24", "", "10.0.0.0/16", "", gatewayExcluded, "排除"},
		{"10.0.1.0/24", "", "10.0.1.0/25", "10.0.1.128/25", existingRoute, "已有路由"},
		{"10.0.1.0/32", "", "", "", tunnelAddress, "本机隧道"},
		{"10.0.1.1/32", "", "", "", gatewayAddress, "网关地址"},
		{"10.0.1.0/31", "", "", "", tunnelAddress | gatewayAddress, "网关地址"},
	} {
		s := &session.ConnSession{MTU: 1399, VPNAddress: "10.0.1.0"}
		if tc.include != "" {
			s.SplitInclude = []string{tc.include}
		}
		if tc.exclude != "" {
			s.SplitExclude = []string{tc.exclude}
		}
		var local []netip.Prefix
		if tc.existing != "" {
			local = []netip.Prefix{prefix(tc.existing)}
		}
		p, e := planSystemScope(s, netip.MustParseAddr("10.0.1.1"), local, []netip.Prefix{prefix(tc.scope)})
		var issue *systemPlanIssue
		if !errors.Is(e, errSystemScope) || !errors.As(e, &issue) || issue.reasons != tc.want || issue.remaining != 0 || p.allowed != nil || !strings.Contains(issue.advice(), tc.hint) {
			t.Fatal(tc, e)
		}
	}
}

func TestSystemDNSReasons(t *testing.T) {
	scope := []netip.Prefix{netip.MustParsePrefix("10.7.0.0/24")}
	existing := []netip.Prefix{netip.MustParsePrefix("10.7.0.32/28")}
	gateway := netip.MustParseAddr("10.7.0.1")
	s := &session.ConnSession{MTU: 1399, VPNAddress: "10.7.0.2", SplitInclude: []string{"10.7.0.0/25"}, SplitExclude: []string{"10.7.0.64/26"}}
	for _, tc := range []struct {
		dns   []string
		want  scopeReason
		label string
	}{
		{nil, 0, "没有下发"},
		{[]string{"secret.invalid", "::1", "203.0.113.1"}, outsidePrivate, "非私网"},
		{[]string{"10.7.1.53"}, outsideScene, "场景未包含"},
		{[]string{"10.7.0.133"}, outsideInclude, "网关范围外"},
		{[]string{"10.7.0.65"}, gatewayExcluded, "明确排除"},
		{[]string{"10.7.0.33"}, existingRoute, "已有路由"},
		{[]string{"10.7.0.1", "10.7.0.2"}, gatewayAddress | tunnelAddress, "端点"},
		{[]string{"10.7.0.65", "10.7.0.33", "10.7.0.133", "10.7.1.53", "10.7.0.33"}, gatewayExcluded | existingRoute | outsideInclude | outsideScene, "已有路由"},
	} {
		s.DNS = tc.dns
		p, e := planSystemScope(s, gateway, existing, scope)
		var issue *systemPlanIssue
		if !errors.Is(e, errSystemDNS) || !errors.As(e, &issue) || issue.reasons != tc.want || issue.candidate != 256 || issue.permitted != 64 || issue.remaining != 46 || p.allowed != nil {
			t.Fatal(tc.want, e)
		}
		lines := issue.details()
		text := strings.Join(lines[:], " ") + issue.advice()
		if !strings.Contains(text, tc.label) || strings.Contains(text, "10.7.") || strings.Contains(text, "secret") || strings.Contains(text, "203.0.") {
			t.Fatal(text)
		}
		if tc.want&existingRoute != 0 && strings.Count(strings.Join(lines[:], " "), "已有路由") != 1 {
			t.Fatal("duplicate conflict")
		}
		s.DNS = append(s.DNS, "10.7.0.53")
		p, e = planSystemScope(s, gateway, existing, scope)
		if e != nil || len(p.dns) != 1 || p.dns[0].String() != "10.7.0.53" {
			t.Fatal("valid DNS lost")
		}
	}
}
