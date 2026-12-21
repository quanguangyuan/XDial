package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

func TestSOCKSSharePrefs(t *testing.T) {
	var p startupPrefs
	if p.sharePort() != 0 || p.socksPort() != 5181 {
		t.Fatal("sharing must be off by default with the Mac port")
	}
	p.SOCKSShare, p.SOCKSPort = true, 80
	if p.sharePort() != 5181 {
		t.Fatal("an invalid saved port falls back to the default")
	}
	p.SOCKSPort = 1080
	if p.sharePort() != 1080 {
		t.Fatal("saved port ignored")
	}
	b, _ := json.Marshal(startupPrefs{AutoConnect: true})
	if strings.Contains(string(b), "socks") {
		t.Fatal("off sharing must not change startup.json")
	}
	for in, want := range map[string]bool{"1024": true, " 65535 ": true, "1023": false, "65536": false, "5181x": false, "": false} {
		if _, ok := parseSOCKSPort(in); ok != want {
			t.Fatalf("port %q", in)
		}
	}
}

func TestPacketShareRequestIsReviewed(t *testing.T) {
	sel := systemSelection{server: "vpn.example.test"}
	plain := packetRequest(sel)
	if packetShareRequest(sel, 0) != plain {
		t.Fatal("no share keeps the old request")
	}
	body := packetShareRequest(sel, 1080)
	base, port, err := splitPacketShare(body)
	if err != nil || base != plain || port != 1080 {
		t.Fatal("share request does not round-trip")
	}
	slot := strings.Repeat("a", 64)
	if host, err := packetServer(slot, body); err != nil || host != sel.server {
		t.Fatal("gateway parse must ignore the share line")
	}
	for _, bad := range []string{plain + socksShareMarker + "80", plain + socksShareMarker + "01080", plain + socksShareMarker + "1080\n", plain + socksShareMarker} {
		if _, _, err := splitPacketShare(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	if _, err := reviewedPacket("{}", slot, plain+socksShareMarker+"80"); err == nil {
		t.Fatal("malformed share must fail review")
	}
}

func TestShareSOCKSConfig(t *testing.T) {
	p := config.Profile{ActiveScenarioID: "scene",
		Lines:     []config.Line{{ID: "vpn1", Name: "test", Type: config.LineTypeVPN, Enabled: true, VPNServer: "vpn.invalid"}},
		RuleSets:  []config.RuleSet{{ID: "d", Name: "d", Enabled: true, Type: config.RuleSetTypeManual, Domains: []string{"example.com"}}, {ID: "i", Name: "i", Enabled: true, Type: config.RuleSetTypeManual, CIDRs: []string{"192.0.2.0/24"}}},
		Scenarios: []config.Scenario{{ID: "scene", Name: "t", DefaultLineID: "direct", Bindings: []config.RuleBinding{{RuleSetID: "d", LineID: "vpn1"}, {RuleSetID: "i", LineID: "vpn1"}}}}}
	raw, err := config.GenerateSingBoxAndroid(&p, t.TempDir(), []string{"192.0.2.53"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := shareSOCKS(string(raw), 5181)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Inbounds []map[string]any `json:"inbounds"`
		Route    struct {
			Final string           `json:"final"`
			Rules []map[string]any `json:"rules"`
		} `json:"route"`
	}
	if json.Unmarshal([]byte(out), &doc) != nil || len(doc.Inbounds) != 2 {
		t.Fatal("inbound not added")
	}
	in := doc.Inbounds[1]
	if in["type"] != "socks" || in["listen"] != "127.0.0.1" || in["listen_port"] != float64(5181) || in["users"] != nil || in["xdial_flow_metadata"] != nil || doc.Inbounds[0]["type"] != "tun" {
		t.Fatal("inbound must be loopback-only, unauthenticated plain SOCKS", in)
	}
	var hijack, resolve int = -1, -1
	for i, r := range doc.Route.Rules {
		if r["action"] == "hijack-dns" {
			hijack = i
		}
		if r["inbound"] != nil {
			if resolve >= 0 || r["action"] != "resolve" || r["server"] != nil {
				t.Fatal("only one resolve rule may name the inbound", r)
			}
			resolve = i
		}
	}
	if hijack < 0 || resolve != hijack+1 || len(doc.Route.Rules) != countRules(t, raw)+1 || doc.Route.Final != "direct" {
		t.Fatal("scene rules must stay intact with one resolve step after DNS hijacking")
	}
	// The original config is unchanged otherwise.
	var before, after map[string]json.RawMessage
	json.Unmarshal(raw, &before)
	json.Unmarshal([]byte(out), &after)
	for k := range before {
		var a, b bytes.Buffer
		json.Compact(&a, before[k])
		json.Compact(&b, after[k])
		if k != "inbounds" && k != "route" && a.String() != b.String() {
			t.Fatalf("section %s changed", k)
		}
	}
	if _, err := shareSOCKS(out, 5181); err == nil {
		t.Fatal("must not add a second inbound")
	}
	if _, err := shareSOCKS(string(raw), 80); err == nil {
		t.Fatal("privileged port accepted")
	}
	if _, err := shareSOCKS(`{"inbounds":[{"type":"tun"}],"route":{"rules":[{"action":"sniff"}]}}`, 5181); err == nil {
		t.Fatal("config without DNS hijacking accepted")
	}
}

func countRules(t *testing.T, raw []byte) int {
	var doc struct {
		Route struct {
			Rules []json.RawMessage `json:"rules"`
		} `json:"route"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		t.Fatal("bad config")
	}
	return len(doc.Route.Rules)
}

func TestSOCKSShareStatus(t *testing.T) {
	on := startupPrefs{SOCKSShare: true}
	for _, c := range []struct {
		st   generalState
		want string
	}{
		{generalState{prefs: on}, "连接后开始监听 127.0.0.1:5181"},
		{generalState{prefs: on, connected: true}, "重连后生效"},
		{generalState{prefs: on, connected: true, sessionSOCKS: 5181, socksKnown: true, socksListening: true}, "正在监听 127.0.0.1:5181"},
		{generalState{prefs: on, connected: true, sessionSOCKS: 5181, socksKnown: true}, "端口 5181 未在监听"},
		{generalState{prefs: on, connected: true, sessionSOCKS: 5181}, "暂时无法确认"},
		{generalState{connected: true, sessionSOCKS: 5181}, "重连后生效"},
		{generalState{}, "按当前场景分流"},
	} {
		if got := socksShareStatus(c.st); !strings.Contains(got, c.want) {
			t.Fatalf("%+v: %q", c.st, got)
		}
	}
}
