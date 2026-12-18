package main

import (
	"fmt"
	"github.com/kafeifei/xdial/core/config"
	"strings"
	"testing"
)

func TestEndpointEditor(t *testing.T) {
	lib, e := initialLibrary("")
	if e != nil {
		t.Fatal(e)
	}
	for _, k := range lineKinds[1:] {
		fields := endpointFields(k, config.Line{})
		fields[0].Value = protocolTitle(k)
		if k != config.LineTypeTailscale {
			fields[1].Value = "proxy.invalid"
			fields[3].Value = "synthetic-test-only"
			if k == config.LineTypeVMess {
				fields[3].Value = "11111111-1111-4111-8111-111111111111"
			}
			if k == config.LineTypeShadowsocks {
				fields[4].Selected = 2
			}
			if !fields[3].Secret {
				t.Fatal("unmasked")
			}
		}
		lib, e = editLibrary(lib, catalogEdit{op: "endpoint", protocol: k, fields: fields})
		if e != nil {
			t.Fatal(k, e)
		}
		c, e := projectLibrary(lib)
		if e != nil || strings.Contains(fmt.Sprint(c), "synthetic-test-only") {
			t.Fatal("projection")
		}
		var id string
		for _, row := range c.lines {
			if row.kind == k {
				id = row.id
			}
		}
		if id == "" {
			t.Fatal("missing", k)
		}
		if len(fields) == 5 {
			fields[3].Value = ""
			fields[1].Value = "changed.invalid"
			if _, e := editLibrary(lib, catalogEdit{op: "endpoint", id: id, protocol: k, fields: fields}); e == nil {
				t.Fatal("redirect accepted")
			}
			fields[1].Value = "proxy.invalid"
		}
		fields[0].Value += " edited"
		lib, e = editLibrary(lib, catalogEdit{op: "endpoint", id: id, protocol: k, fields: fields})
		if e != nil {
			t.Fatal(k, e)
		}
		lib, e = editLibrary(lib, catalogEdit{op: "endpointState", id: id, enabled: false})
		if e != nil {
			t.Fatal(k, e)
		}
	}
}
func TestPacketProxyBinding(t *testing.T) {
	if !packetCompiler {
		t.Skip("Wintun packet engine is built only for Windows and Linux")
	}
	p := scopedFixture()
	p.Lines = append(p.Lines, config.Line{ID: "local-proxy", Name: "proxy", Type: config.LineTypeTrojan, Enabled: true, TrojanServer: "proxy.invalid", TrojanPort: 443, TrojanPassword: "synthetic-only"})
	p.Scenarios[0].Bindings[0].LineID = "local-proxy"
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
		t.Fatal(e)
	}
	cfg, e := compilePacket(raw, t.TempDir(), "XDial-Test", []string{"192.0.2.53"}, 1400, nil)
	if e != nil || !strings.Contains(cfg, "proxy.invalid") {
		t.Fatal("missing proxy outbound", e)
	}
	if _, e = editLibrary(lib, catalogEdit{op: "endpointState", id: "local-proxy", enabled: false}); e == nil {
		t.Fatal("disabled referenced proxy")
	}
}
