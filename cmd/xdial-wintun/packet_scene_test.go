package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func checkPacketSeed(t *testing.T, lib string, c catalog) {
	t.Helper()
	if !packetCompiler {
		return // The packet engine is built only for Windows and Linux.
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
