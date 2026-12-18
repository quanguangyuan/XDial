package main

import (
	"bytes"
	"net/netip"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

// Block a specific child before the parent suffix. Unknown or missing names
// are also rejected. Both orders exercise a positive control on the same IP.
func sharedDomainFixture(target netip.Prefix) *config.Profile {
	p := domainFixture(target, true)
	p.RuleSets[1].CIDRs = nil
	p.RuleSets[1].Domains = []string{"blocked.example.invalid"}
	p.Scenarios[0].DefaultLineID = "direct"
	return p
}

type domainFlow struct {
	packet  []byte
	blocked bool
}

func sharedDomainFlows(t *testing.T, order string) []domainFlow {
	t.Helper()
	var flows []domainFlow
	for _, key := range order {
		host := "app.example.invalid"
		if key == 'b' {
			host = "blocked.example.invalid"
		} else if key != 'a' {
			t.Fatal("invalid shared-IP test order")
		}
		flows = append(flows, domainFlow{domainDatagram(t, host), key == 'b'})
	}
	return flows
}

func allowedDomainPackets(flows []domainFlow) [][]byte {
	var allowed [][]byte
	for _, flow := range flows {
		if !flow.blocked {
			allowed = append(allowed, flow.packet)
		}
	}
	return allowed
}

func TestDomainSharedSession(t *testing.T) {
	target := netip.MustParsePrefix("10.1.2.3/32")
	p := sharedDomainFixture(target)
	if _, err := scopedRules(p, target, "test"); err == nil {
		t.Fatal("live mode accepted domain rules")
	}
	if _, err := checkedDomainLab(p, target, "test"); err != nil {
		t.Fatal(err)
	}
	cfg, err := compileScope(p, target, "test", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, order := range []string{"aba", "bab"} {
		flows := sharedDomainFlows(t, order)
		allowed := allowedDomainPackets(flows)
		if len(allowed) != strings.Count(order, "a") || bytes.Equal(flows[0].packet, flows[2].packet) {
			t.Fatal("not independent")
		}
		for i, flow := range flows {
			host := "app.example.invalid"
			if order[i] == 'b' {
				host = "blocked.example.invalid"
			}
			out, err := matchPreview(cfg, target, 2, host)
			if err != nil || !out.domain || out.vpn == flow.blocked || (out.binding == 1) != flow.blocked {
				t.Fatal(order, i, out, err)
			}
		}
	}
}

func TestDomainPairSummary(t *testing.T) {
	a := previewOutcome{binding: 1, domain: true, vpn: true}
	for _, tc := range []struct {
		a, b previewOutcome
		want string
	}{
		{a, a, "更具体的后缀"},
		{a, previewOutcome{binding: 2, vpn: true}, "匹配路径不同"},
		{a, previewOutcome{}, "独立连接"},
		{previewOutcome{}, previewOutcome{}, "默认出口"},
		{previewOutcome{binding: 1}, previewOutcome{binding: 1}, "网段映射"},
	} {
		if !strings.Contains(pairSummary(tc.a, tc.b), tc.want) {
			t.Fatal(tc.want)
		}
	}
}
