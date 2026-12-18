package main

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

func TestExclusionRoundTrip(t *testing.T) {
	p := scopedFixture()
	raw, _ := json.Marshal(p)
	lib, err := config.NewProfileLibrary(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	target := netip.MustParsePrefix("10.1.2.3/32")
	var original, inverted string
	for _, invert := range []bool{false, true, false} {
		c, e := projectLibrary(lib)
		if e != nil {
			t.Fatal(e)
		}
		edit, e := c.manualDraft(lib, "first")
		if e != nil {
			t.Fatal(e)
		}
		edit.name = "Network"
		edit.invert = invert
		edit.networks = "192.0.2.5, 10.1.2.0/24, 192.0.2.5"
		lib = editTestApply(t, lib, edit)
		c, e = projectLibrary(lib)
		if e != nil {
			t.Fatal(e)
		}
		again, e := c.manualDraft(lib, "first")
		if e != nil || again.invert != invert || again.networks != "192.0.2.5/32\r\n10.1.2.0/24" {
			t.Fatal("saved rule mismatch", e)
		}
		for _, r := range c.rules {
			if r.id == "first" && (strings.HasPrefix(r.label, "排除 · ") != invert || !r.editable) {
				t.Fatal("missing exclusion label")
			}
		}
		body, e := c.scenarioPlan(lib, c.active, target)
		if e != nil || strings.Contains(body, "192.0.2.") {
			t.Fatal(body, e)
		}
		key, e := c.librarySignal("nonce", lib, target)
		if e != nil {
			t.Fatal(e)
		}
		if invert {
			if key == original || !strings.Contains(body, "第 2 条映射 → VPN") || !strings.Contains(body, "排除 · 网段") {
				t.Fatal(body)
			}
			inverted = key
		} else {
			if key == inverted || (original != "" && key != original) || !strings.Contains(body, "第 1 条映射 → 直连改为阻断") {
				t.Fatal(body)
			}
			original = key
		}
	}
}

func TestExclusionRejectMixed(t *testing.T) {
	for _, bad := range []catalogEdit{{networks: ""}, {networks: "::/0"}, {networks: "10.0.0.0/8,::/0"}, {domains: "example.invalid", networks: "10.0.0.0/8"}} {
		bad.op = "manualRule"
		bad.name = "Exclude"
		bad.invert = true
		bad.enabled = true
		editTestReject(t, editFixture, bad)
	}
	for _, blocks := range [][]string{nil, {"::/0"}, {"10.0.0.1/8"}, {"invalid"}} {
		p := scopedFixture()
		p.RuleSets[0].Invert = true
		p.RuleSets[0].CIDRs = blocks
		if simpleManual(&p.RuleSets[0]) {
			t.Fatal("invalid imported exclusion editable")
		}
		if _, err := scopedRules(p, netip.MustParsePrefix("10.1.2.3/32"), "test"); err == nil {
			t.Fatal("invalid exclusion compiled")
		}
	}
}
