package main

import (
	"encoding/json"
	"net/netip"
	"testing"

	tun "github.com/sagernet/sing-tun"
)

func TestCheckRoute(t *testing.T) {
	for _, tt := range []struct {
		cidr string
		ok   bool
	}{
		{"0.0.0.0/0", false}, {"10.0.0.0/7", false}, {"172.16.0.0/11", false}, {"10.20.0.1/24", false}, {"192.168.0.0/16", false}, {"10.3.0.0/24", false}, {"fd00::/64", false}, {"10.4.0.0/24", true}, {"172.20.0.1/32", true},
	} {
		t.Run(tt.cidr, func(t *testing.T) {
			err := checkRoute(netip.MustParsePrefix(tt.cidr), netip.MustParseAddr("10.3.0.7"), []netip.Prefix{netip.MustParsePrefix("192.168.5.12/24")})
			if (err == nil) != tt.ok {
				t.Fatalf("unexpected result %v", err)
			}
		})
	}
}

type monitor struct{ tun.DefaultInterfaceMonitor }

func TestAdapterScope(t *testing.T) {
	target := netip.MustParsePrefix("10.5.0.0/24")
	o := tun.Options{Name: "test", AutoRoute: true, InterfaceMonitor: &monitor{}, DNSMode: tun.DNSModeDisabled, Inet4Address: []netip.Prefix{netip.MustParsePrefix(adapterAddress)}, Inet4RouteAddress: []netip.Prefix{target}}
	if err := validateAdapter(&o, target, "test"); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*tun.Options){func(o *tun.Options) { o.Inet4RouteAddress = nil }, func(o *tun.Options) { o.Inet6Address = []netip.Prefix{netip.MustParsePrefix("fd00::1/126")} }, func(o *tun.Options) { o.DNSMode = "" }, func(o *tun.Options) { o.StrictRoute = true }, func(o *tun.Options) { o.Name = "unexpected" }, func(o *tun.Options) { o.AutoRoute = false }} {
		v := o
		mutate(&v)
		if validateAdapter(&v, target, "test") == nil {
			t.Fatal("unexpected adapter accepted")
		}
	}
}
func TestPacketConfig(t *testing.T) {
	target := netip.MustParsePrefix("10.5.0.0/24")
	cfg, err := packetConfig(target, "test")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Inbounds []struct {
			Address []string
			Routes  []string `json:"route_address"`
			DNS     string   `json:"dns_mode"`
			Stack   string
			Name    string `json:"interface_name"`
			Auto    bool   `json:"auto_route"`
		}
		Route struct{ Final string }
	}
	if err = json.Unmarshal([]byte(cfg), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Inbounds) != 1 || doc.Route.Final != "vpn" {
		t.Fatalf("unexpected plan: %+v", doc)
	}
	in := doc.Inbounds[0]
	if len(in.Address) != 1 || in.Address[0] != adapterAddress || len(in.Routes) != 1 || in.Routes[0] != target.String() || in.Stack != "gvisor" || in.DNS != "disabled" || !in.Auto || in.Name != "test" {
		t.Fatalf("bad plan: %+v", in)
	}
}
