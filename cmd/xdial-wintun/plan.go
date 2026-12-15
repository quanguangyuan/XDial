package main

import (
	"encoding/json"
	"errors"
	"net/netip"

	"github.com/kafeifei/xdial/core/config"
	tun "github.com/sagernet/sing-tun"
)

var privateRanges = []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16")}

const adapterAddress = "198.18.0.1/30"

// Capture only an explicit private prefix. Reject overlaps before signing in.
func checkRoute(target netip.Prefix, gateway netip.Addr, local []netip.Prefix) error {
	valid := false
	for _, block := range privateRanges {
		if target.Bits() >= block.Bits() && block.Contains(target.Addr()) {
			valid = true
		}
	}
	if !valid || target.Masked() != target || !gateway.Is4() || target.Contains(gateway) {
		return errors.New("unsafe route or gateway")
	}
	for _, network := range local {
		if network.Overlaps(target) || network.Overlaps(netip.MustParsePrefix(adapterAddress)) {
			return errors.New("local network overlap")
		}
	}
	return nil
}

// Build an ephemeral, single VPN scenario. The prefix controls capture only.
// No credentials or user rules are written back to the source library.
func packetConfig(target netip.Prefix, name string) (string, error) {
	profile := &config.Profile{Lines: []config.Line{{ID: "selected", Name: "Selected VPN", Type: config.LineTypeVPN, Enabled: true}}, Scenarios: []config.Scenario{{ID: "capture", Name: "Capture", DefaultLineID: "selected"}}, ActiveScenarioID: "capture"}
	raw, err := config.GenerateSingBoxFor(profile, 0, "", config.PlatformNE, "")
	if err != nil {
		return "", err
	}
	return scopedPacketConfig(raw, target, name)
}

func scopedPacketConfig(raw []byte, target netip.Prefix, name string) (string, error) {
	var err error
	var doc map[string]json.RawMessage
	if err = json.Unmarshal(raw, &doc); err != nil {
		return "", err
	}
	var inputs []map[string]any
	if json.Unmarshal(doc["inbounds"], &inputs) != nil || len(inputs) != 1 || inputs[0]["type"] != "tun" || inputs[0]["stack"] != "gvisor" {
		return "", errors.New("unexpected packet ingress")
	}
	in := inputs[0]
	in["interface_name"] = name
	in["address"] = []string{adapterAddress}
	in["mtu"] = 1400
	in["auto_route"] = true
	in["dns_mode"] = tun.DNSModeDisabled
	in["route_address"] = []string{target.String()}
	doc["inbounds"], err = json.Marshal(inputs)
	if err != nil {
		return "", err
	}
	result, err := json.Marshal(doc)
	return string(result), err
}

func validateAdapter(o *tun.Options, target netip.Prefix, name string) error {
	if o == nil || o.Name != name || o.FileDescriptor != 0 || !o.AutoRoute || o.StrictRoute || o.DNSMode != tun.DNSModeDisabled || len(o.Inet6Address) != 0 || len(o.Inet4Address) != 1 || o.Inet4Address[0] != netip.MustParsePrefix(adapterAddress) || o.InterfaceMonitor == nil {
		return errors.New("unexpected adapter options")
	}
	// Inspect the requested ranges before the OS-specific route expansion.
	if len(o.Inet4RouteAddress) != 1 || o.Inet4RouteAddress[0] != target || len(o.Inet6RouteAddress) != 0 || len(o.Inet4RouteExcludeAddress) != 0 || len(o.Inet6RouteExcludeAddress) != 0 {
		return errors.New("unexpected capture range")
	}
	return nil
}
