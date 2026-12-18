package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

func checkPacketSeed(t *testing.T, lib string, c catalog) {
	t.Helper()
	if !packetCompiler {
		return // The packet engine is built only for Windows.
	}
	count := 0
	for _, sc := range c.scenes {
		if sc.vpnID == "" {
			continue
		}
		count++
		next, e := editLibrary(lib, catalogEdit{op: "select", id: sc.id})
		if e != nil {
			t.Fatal(e)
		}
		active, e := projectLibrary(next)
		if e != nil {
			t.Fatal(e)
		}
		sel := active.systemSelection(false)
		raw, e := reviewedPacket(next, accountSlot(editionName(), sel), packetRequest(sel))
		if e != nil {
			t.Fatal(e)
		}
		cfg, e := compilePacket(raw, t.TempDir(), "XDial-Test", []string{"192.0.2.53"}, 1390, employeeRules)
		if e != nil {
			t.Fatal(e)
		}
		if !strings.Contains(cfg, "hijack-dns") || !strings.Contains(cfg, ".srs") || strings.Contains(cfg, "https://") {
			t.Fatal("expected local SRS and DNS interception")
		}
		if _, e := compilePacket(raw, t.TempDir(), "XDial-Test", []string{"192.0.2.53"}, 1390, nil); e == nil {
			t.Fatal("missing rules accepted")
		}
		corrupt := make(map[string]string)
		for u := range employeeRules {
			corrupt[u] = "YmFk"
		}
		if _, e := compilePacket(raw, t.TempDir(), "XDial-Test", []string{"192.0.2.53"}, 1390, corrupt); e == nil {
			t.Fatal("malformed SRS accepted")
		}
	}
	t.Log("compiled VPN scenarios", count, "bundled resources", len(employeeRules))
}

func TestPacketReview(t *testing.T) {
	p := scopedFixture()
	data, _ := json.Marshal(p)
	lib, e := initialLibrary(string(data))
	if e != nil {
		t.Fatal(e)
	}
	c, e := projectLibrary(lib)
	if e != nil {
		t.Fatal(e)
	}
	sel := c.systemSelection(false)
	slot, body := accountSlot(editionName(), sel), packetRequest(sel)
	req := "@" + slot + "\n" + body
	rec, e := encodeGateway(req)
	if e != nil {
		t.Fatal(e)
	}
	if v, e := rec.decode(); e != nil || v != req {
		t.Fatal("record")
	}
	if _, e = reviewedPacket(lib, slot, body); e != nil {
		t.Fatal(e)
	}
	if _, e = reviewedPacket(lib, strings.Repeat("0", 64), body); e == nil {
		t.Fatal("slot changed")
	}
	sel.revision[0] ^= 1
	if _, e = reviewedPacket(lib, slot, packetRequest(sel)); e == nil {
		t.Fatal("revision changed")
	}
	for _, bad := range []string{body, req + "\n10.0.0.0/8", strings.Replace(req, packetMarker, packetMarker+"0", 1)} {
		if _, e = encodeGateway(bad); e == nil {
			t.Fatal("invalid record accepted")
		}
	}
	if _, e = reviewedPacket(lib, slot, strings.Replace(body, sel.server, "changed.invalid", 1)); e == nil {
		t.Fatal("gateway changed")
	}
}

func TestPacketProfileIgnoresUnusedResources(t *testing.T) {
	p := scopedFixture()
	p.Lines = append(p.Lines,
		config.Line{ID: "group", Name: "group", Type: config.LineTypeSelector, Enabled: true},
		config.Line{ID: "spare", Name: "spare", Type: config.LineTypeTrojan, Enabled: true, TrojanServer: "spare.invalid", TrojanPort: 443, TrojanPassword: "synthetic-only"})
	p.RuleSets = append(p.RuleSets, config.RuleSet{ID: "native", Enabled: true, Type: config.RuleSetTypeManual, NativeRule: json.RawMessage(`{"domain":["unused.invalid"]}`)})
	p.RuleSets[1].FetchLineID = "spare"
	p.Scenarios = append(p.Scenarios, config.Scenario{ID: "other", DefaultLineID: "group", Bindings: []config.RuleBinding{{RuleSetID: "native", LineID: "spare"}}})
	lib, e := initialLibrary(string(editJSON(p)))
	if e != nil {
		t.Fatal(e)
	}
	c, e := projectLibrary(lib)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := packetProfile(lib, c.systemSelection(false))
	if e != nil {
		t.Fatal("unused group or rule blocked the scene:", e)
	}
	got, e := config.ParseRuntimeProfile([]byte(raw))
	if e != nil {
		t.Fatal(e)
	}
	if len(got.Scenarios) != 1 || got.ActiveScenarioID != "active" || len(got.RuleSets) != 2 || slices.ContainsFunc(got.Lines, func(l config.Line) bool { return l.ID == "group" || l.ID == "spare" }) {
		t.Fatalf("unrelated resources compiled: %d scenes, %d rules, %+v", len(got.Scenarios), len(got.RuleSets), got.Lines)
	}
	if got.RuleSets[1].FetchLineID != "" || strings.Contains(raw, "spare.invalid") {
		t.Fatal("fetch line pulled an unrelated outbound into the engine")
	}

	// A resource the active scene does use is still checked.
	p.Scenarios[0].Bindings[1].RuleSetID = "native"
	lib, e = initialLibrary(string(editJSON(p)))
	if e != nil {
		t.Fatal(e)
	}
	if c, e = projectLibrary(lib); e != nil {
		t.Fatal(e)
	}
	if _, e = packetProfile(lib, c.systemSelection(false)); e != errSceneUnsupported {
		t.Fatal("referenced native rule accepted", e)
	}
}
