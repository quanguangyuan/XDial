package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestHomeEdition(t *testing.T) {
	lib, e := initialLibrary(employeeProfile)
	if e != nil {
		t.Fatal("bad seed")
	}
	c, e := projectLibrary(lib)
	if e != nil {
		t.Fatal("unusable library")
	}
	if employeeProfile == "" {
		if c.accountServer(false) != "" || len(c.scenes) != 1 {
			t.Fatal("public preset")
		}
	} else {
		checkPacketSeed(t, lib, c)
		policy, e := c.policy(lib)
		if e != nil || !c.hasRegions || !c.hasWifi {
			t.Fatal("missing activation policy")
		}
		for code, id := range employeeRegions {
			if code == "*" {
				code = "US"
			}
			match, e := policy.pick("", code)
			if e != nil || match.ID != id {
				t.Fatal("preset mapping not applied")
			}
		}
		for _, sc := range policy.scenes {
			for _, ssid := range sc.MatchSSIDs {
				pick, e := policy.pick(ssid, "CN")
				if e != nil || pick.ID != sc.ID || pick.Reason != "wifi" {
					t.Fatal("wifi priority")
				}
			}
		}
		t.Log("validated region mappings", len(policy.regions))
		t.Logf("employee scenes %d, active VPN %t", len(c.scenes), c.accountServer(false) != "")
		if c.accountServer(false) == "" {
			t.Fatal("missing initial VPN")
		}
	}
	p := scopedFixture()
	raw, _ := json.Marshal(p)
	if _, e = initialLibrary(string(raw)); e != nil {
		t.Fatal(e)
	}
	if _, e = initialLibrary("{}"); e == nil {
		t.Fatal("empty seed accepted")
	}
}
func TestHomeSlot(t *testing.T) {
	sel := systemSelection{line: "line1", server: "gateway.test:443"}
	slot := accountSlot("public", sel)
	if !validSlot(slot) || slot == accountSlot("employee", sel) {
		t.Fatal("edition collision")
	}
	for _, alt := range []systemSelection{{line: "line2", server: sel.server}, {line: "line1", server: "other.test"}, {}} {
		if accountSlot("public", alt) == slot {
			t.Fatal("reused slot")
		}
	}
	for _, p := range []string{sel.server, sel.server + "\n10.0.0.0/8"} {
		raw := "@" + slot + "\n" + p
		record, e := encodeGateway(raw)
		if e != nil {
			t.Fatal(e)
		}
		v, e := record.decode()
		if e != nil || v != raw {
			t.Fatal("record")
		}
		k, endpoint, e := unpackDial(v)
		if e != nil || k != slot || endpoint != p || systemSignalID("id", v) == systemSignalID("id", p) {
			t.Fatal("unbound dial")
		}
	}
	for _, bad := range []string{"@../bad\ngateway.test", "@" + slot + "\n", "@" + slot + "\ngateway.test\n0.0.0.0/0"} {
		if _, e := encodeGateway(bad); e == nil {
			t.Fatal("unsafe payload")
		}
	}
	if (savedAccount{sel.server, "  ", "x"}).valid() || !(savedAccount{sel.server, "a", strings.Repeat(" ", 2)}).valid() {
		t.Fatal("validation")
	}
}
