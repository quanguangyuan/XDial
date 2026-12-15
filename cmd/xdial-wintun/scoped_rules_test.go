package main

import (
	"encoding/json"
	"github.com/kafeifei/xdial/core/config"
	"net/netip"
	"strings"
	"testing"
)

func scopedFixture() *config.Profile {
	return &config.Profile{ActiveScenarioID: "active", Lines: []config.Line{{ID: "one", Type: config.LineTypeVPN, Enabled: true, VPNServer: "private.example.invalid"}}, RuleSets: []config.RuleSet{
		{ID: "first", Enabled: true, Type: config.RuleSetTypeManual, CIDRs: []string{"10.0.0.0/8"}},
		{ID: "second", Enabled: true, Type: config.RuleSetTypeManual, CIDRs: []string{"10.1.2.0/24"}},
	}, Scenarios: []config.Scenario{{ID: "active", DefaultLineID: "one", Bindings: []config.RuleBinding{{RuleSetID: "first", LineID: "direct"}, {RuleSetID: "second", LineID: "one"}}}}}
}
func TestScopedOrderAndSignals(t *testing.T) {
	target := netip.MustParsePrefix("10.1.2.3/32")
	p := scopedFixture()
	var previous string
	for i := 0; i < 2; i++ {
		raw, _ := json.Marshal(p)
		lib, err := config.NewProfileLibrary(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		c, err := projectLibrary(lib)
		if err != nil {
			t.Fatal(err)
		}
		key, err := c.librarySignal("nonce", lib, target)
		if err != nil {
			t.Fatal(err)
		}
		again, e := c.librarySignal("nonce", lib, target)
		if e != nil || again != key || previous == key || key == c.signalID("nonce") {
			t.Fatal("mode or policy not pinned")
		}
		if _, e = c.librarySignal("nonce", lib+" ", target); e != errChanged {
			t.Fatal("accepted stale library")
		}
		other, e := c.librarySignal("nonce", lib, netip.MustParsePrefix("10.1.2.4/32"))
		if e != nil || other == key {
			t.Fatal("target not pinned")
		}
		previous = key
		cfg, err := scopedRules(p, target, "test")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(cfg, "private.example.invalid") || strings.Contains(cfg, "hijack-dns") || strings.Contains(cfg, "\"outbound\":\"direct\"") {
			t.Fatal("unsafe plan")
		}
		var doc struct {
			Route struct {
				Rules []struct{ Action, Outbound string }
			}
		}
		if json.Unmarshal([]byte(cfg), &doc) != nil || len(doc.Route.Rules) != 2 || doc.Route.Rules[i].Action != "reject" || doc.Route.Rules[1-i].Outbound != "vpn" {
			t.Fatal("lost rule order")
		}
		b := p.Scenarios[0].Bindings
		b[0], b[1] = b[1], b[0]
	}
}
func TestScopedRefuseUnsupported(t *testing.T) {
	for i, change := range []func(*config.Profile){
		func(p *config.Profile) { p.RuleSets[0].Domains = []string{"example.invalid"} },
		func(p *config.Profile) { p.RuleSets[0].Enabled = false },
		func(p *config.Profile) { p.RuleSets[0].CIDRs = []string{"::/0"} },
		func(p *config.Profile) {
			p.RuleSets[0].Invert = true
			p.RuleSets[0].Domains = []string{"unsupported.invalid"}
		},
		func(p *config.Profile) { p.Scenarios[0].Bindings = nil },
		func(p *config.Profile) { p.Scenarios[0].Bindings[0].LineID = "group" },
		func(p *config.Profile) { p.Scenarios[0].Bindings[0].SubscriptionID = "remote" },
		func(p *config.Profile) { p.Lines[0].AllowInsecure = true },
		func(p *config.Profile) {
			p.Lines = append(p.Lines, config.Line{ID: "two", Enabled: true, Type: config.LineTypeVPN})
			p.Scenarios[0].DefaultLineID = "two"
		},
	} {
		p := scopedFixture()
		change(p)
		if cfg, e := scopedRules(p, netip.MustParsePrefix("10.1.2.3/32"), "test"); e == nil || cfg != "" {
			t.Fatal(i)
		}
	}
	for _, addr := range []string{"10.1.0.0/16", "192.0.2.1/32"} {
		if _, e := scopedRules(scopedFixture(), netip.MustParsePrefix(addr), "test"); e == nil {
			t.Fatal(addr)
		}
	}
}
