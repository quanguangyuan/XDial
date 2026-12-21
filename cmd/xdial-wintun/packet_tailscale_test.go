package main

import (
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

// A Tailscale line stays refused on Windows with its own message, while an
// unused Tailscale line elsewhere in the library never blocks a scene.
func TestPacketProfileRefusesTailscalePrecisely(t *testing.T) {
	p := scopedFixture()
	p.Lines = append(p.Lines, config.Line{ID: "ts", Name: "Tailscale", Type: config.LineTypeTailscale, Enabled: true})
	lib, err := initialLibrary(string(editJSON(p)))
	if err != nil {
		t.Fatal(err)
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = packetProfile(lib, c.systemSelection(false)); err != nil {
		t.Fatal("unused Tailscale line blocked the scene:", err)
	}
	p.Scenarios[0].Bindings[0].LineID = "ts"
	if lib, err = initialLibrary(string(editJSON(p))); err != nil {
		t.Fatal(err)
	}
	c, _ = projectLibrary(lib)
	if _, err = packetProfile(lib, c.systemSelection(false)); err != errPacketTailscale {
		t.Fatal("Tailscale binding not refused precisely:", err)
	}
	p.Scenarios[0].Bindings[0].LineID = "direct"
	p.Lines[0].AllowInsecure = false
	p.RuleSets = append(p.RuleSets, config.RuleSet{ID: "apps", Name: "apps", Enabled: true, Type: config.RuleSetTypeApplication, Processes: []string{"chrome.exe"}})
	p.Scenarios[0].Bindings[1].RuleSetID = "apps"
	if lib, err = initialLibrary(string(editJSON(p))); err != nil {
		t.Fatal(err)
	}
	c, _ = projectLibrary(lib)
	if _, err = packetProfile(lib, c.systemSelection(false)); err != errPacketScene {
		t.Fatal("other refusals changed:", err)
	}
}
