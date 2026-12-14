package config

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"reflect"
	"testing"
)

func TestAndroidUsesCapturedDNSWithoutChangingApple(t *testing.T) {
	profile := &Profile{Lines: []Line{{ID: "direct", Type: LineTypeDirect, Enabled: true}}, Scenarios: []Scenario{{ID: "test", DefaultLineID: "direct"}}, ActiveScenarioID: "test"}
	android, err := GenerateSingBoxAndroid(profile, t.TempDir(), []string{"192.0.2.53", "192.0.2.54"})
	if err != nil {
		t.Fatal(err)
	}
	apple, err := GenerateSingBoxFor(profile, 0, "", PlatformNE, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		data []byte
		want string
	}{{android, "192.0.2.53"}, {apple, "1.1.1.1"}} {
		var doc struct {
			DNS struct {
				Servers []struct {
					Tag    string `json:"tag"`
					Server string `json:"server"`
				} `json:"servers"`
			} `json:"dns"`
		}
		if err := json.Unmarshal(tc.data, &doc); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, server := range doc.DNS.Servers {
			if server.Tag == MobilePublicDNSTag {
				found = true
				if server.Server != tc.want {
					t.Fatalf("resolver=%s want %s", server.Server, tc.want)
				}
			}
		}
		if !found {
			t.Fatal("fallback transport missing")
		}
	}
	for _, servers := range [][]string{nil, {}, {"not-an-ip"}, {"192.0.2.53", "0.0.0.0"}} {
		if _, err := GenerateSingBoxAndroid(profile, t.TempDir(), servers); err == nil {
			t.Fatalf("accepted invalid DNS snapshot %v", servers)
		}
	}
}

func TestAndroidDirectIPv4OnlyDNS(t *testing.T) {
	for _, defaultLine := range []string{"direct", "office"} {
		t.Run(defaultLine, func(t *testing.T) {
			p := &Profile{
				Lines:     []Line{{ID: "direct", Type: LineTypeDirect, Enabled: true}, {ID: "office", Type: LineTypeVPN, Enabled: true, VPNServer: "vpn.example:443"}},
				RuleSets:  []RuleSet{{ID: "office-domains", Type: RuleSetTypeManual, Enabled: true, Domains: []string{"corp.example"}}, {ID: "except", Type: RuleSetTypeManual, Enabled: true, Domains: []string{"except.example"}, Invert: true}},
				Scenarios: []Scenario{{ID: "s", DefaultLineID: defaultLine, Bindings: []RuleBinding{{RuleSetID: "office-domains", LineID: "office"}, {RuleSetID: "except", LineID: "direct"}}}}, ActiveScenarioID: "s",
			}
			dir, servers := t.TempDir(), []string{"192.0.2.53"}
			old, err := GenerateSingBoxAndroid(p, dir, servers)
			if err != nil {
				t.Fatal(err)
			}
			off, err := GenerateSingBoxAndroidWithDirectIPv4Only(p, dir, servers, false)
			if err != nil || !bytes.Equal(old, off) {
				t.Fatalf("disabled policy differs from old API: %v", err)
			}
			on, err := GenerateSingBoxAndroidWithDirectIPv4Only(p, dir, servers, true)
			if err != nil {
				t.Fatal(err)
			}
			var baseline, active SingBoxConfig
			if err := json.Unmarshal(old, &baseline); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(on, &active); err != nil {
				t.Fatal(err)
			}
			previous := baseline.DNS["rules"].([]interface{})
			want := []interface{}{previous[0], map[string]interface{}{
				"type": "logical", "mode": "and", "rules": []interface{}{map[string]interface{}{"query_type": "AAAA"}, map[string]interface{}{"domain_suffix": []interface{}{"except.example"}, "invert": true}},
				"action": "predefined", "rcode": "NOERROR",
			}, previous[1]}
			if defaultLine == "direct" {
				want = append(want, map[string]interface{}{"query_type": "AAAA", "action": "predefined", "rcode": "NOERROR"})
			} else {
				want = append(want, previous[2])
			}
			baseline.DNS["rules"] = want
			for _, outbound := range baseline.Outbounds {
				if outbound["tag"] == "direct" {
					outbound["xdial_ipv4_only_flow_resolver"] = mobilePublicDNSTag
				}
			}
			if !reflect.DeepEqual(baseline, active) {
				t.Fatalf("unexpected policy delta; DNS rules = %v, want %v", active.DNS["rules"], want)
			}
		})
	}
}

func TestAndroidDirectIPv4OnlyDefaultStartup(t *testing.T) {
	if _, err := exec.LookPath("sing-box"); err != nil {
		t.Skip("sing-box not installed")
	}
	p := &Profile{Scenarios: []Scenario{{ID: "s", DefaultLineID: "direct"}}, ActiveScenarioID: "s"}
	cfg, err := GenerateSingBoxAndroidWithDirectIPv4Only(p, t.TempDir(), []string{"192.0.2.53"}, true)
	if err != nil {
		t.Fatal(err)
	}
	singboxCheckConfig(t, cfg, "Android Direct IPv4-only")
}
