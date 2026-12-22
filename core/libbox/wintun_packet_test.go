//go:build with_gvisor && linux && !android && xdial_wintun_engine

package libbox

import (
	"encoding/json"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/config"
	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/checksum"
	"github.com/sagernet/gvisor/pkg/tcpip/header"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
)

// Stop direct sockets before sending any traffic, including DNS.
type blockedPacketSocket chan struct{}

func (b blockedPacketSocket) ProtectSocket(int) error {
	select {
	case b <- struct{}{}:
	default:
	}
	return errors.New("offline test")
}

func TestWintunPacketRouting(t *testing.T) {
	const domains = "https://rules.invalid/domains.srs"
	const ips = "https://rules.invalid/ips.srs"
	resources := map[string][]byte{domains: encodeRuleSetBinary(t, []byte(`{"version":1,"rules":[{"domain_suffix":["example.com"]}]}`)), ips: encodeRuleSetBinary(t, []byte(`{"version":1,"rules":[{"ip_cidr":["192.0.2.0/24"]}]}`))}
	for _, tc := range []struct {
		name                        string
		directDefault, dns, hit, v6 bool
	}{
		{"domain-direct", false, true, true, false}, {"ip-direct", false, false, true, false}, {"default-vpn", false, false, false, false},
		{"domain-vpn", true, true, true, false}, {"ip-vpn", true, false, true, false}, {"default-direct", true, false, false, false},
		{"ipv6-direct", true, false, false, true}, {"ipv6-vpn-contained", false, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			final, match := "vpn1", "direct"
			if tc.directDefault {
				final, match = match, final
			}
			p := config.Profile{
				ActiveScenarioID: "scene",
				Lines:            []config.Line{{ID: "vpn1", Name: "test", Type: config.LineTypeVPN, Enabled: true, VPNServer: "vpn.invalid"}},
				RuleSets: []config.RuleSet{
					{ID: "domains", Name: "domains", Enabled: true, Type: config.RuleSetTypeURL, URL: domains, Format: "binary"},
					{ID: "ips", Name: "ips", Enabled: true, Type: config.RuleSetTypeURL, URL: ips, Format: "binary"},
				},
				Scenarios: []config.Scenario{{ID: "scene", Name: "test", DefaultLineID: final,
					Bindings: []config.RuleBinding{{RuleSetID: "domains", LineID: match}, {RuleSetID: "ips", LineID: match}}}},
			}
			raw, _ := json.Marshal(p)
			cfg, e := CompileWintunPacket(string(raw), t.TempDir(), "XDial-test", 1400, []string{"192.0.2.53"}, resources, nil)
			if e != nil {
				t.Fatal(e)
			}
			fake := newFakeGVisorTun(1400)
			sess := newFakeConnSession()
			sess.VPNAddress = "10.0.0.2"
			sess.MTU = 1400
			defer close(sess.CloseChan)
			client := NewWintunPacketSession(sess, []string{"10.0.0.53"}, func([]byte, bool) bool { return true }, func(o *tun.Options, _ option.TunPlatformOptions) (tun.Tun, error) {
				if o.Name != "XDial-test" || o.MTU != 1400 || o.AutoRoute || o.StrictRoute || o.DNSMode != tun.DNSModeDisabled || len(o.Inet6Address) != 1 || o.Inet6Address[0].String() != WintunPacketIPv6 {
					return nil, errors.New("unexpected tun settings")
				}
				return fake, nil
			})
			guard := make(blockedPacketSocket, 1)
			if e = client.SetSocketProtector(guard); e != nil {
				t.Fatal(e)
			}
			// Linux binds the selected interface before invoking the socket guard.
			// Use the real loopback identity so that bind succeeds offline.
			nics, err := net.Interfaces()
			if err != nil {
				t.Fatal(err)
			}
			bound := false
			for _, nic := range nics {
				if nic.Flags&net.FlagLoopback != 0 && nic.Flags&net.FlagUp != 0 {
					client.SetDefaultInterface(nic.Name, nic.Index)
					bound = true
					break
				}
			}
			if !bound {
				t.Fatal("loopback interface unavailable")
			}
			if e = client.StartResolved("vpn.invalid", "192.0.2.1", "", "", cfg); e != nil {
				t.Fatal(e)
			}
			defer client.Stop()
			dst := []byte{198, 51, 100, 9}
			port := uint16(12345)
			payload := []byte("test")
			if tc.hit {
				dst = []byte{192, 0, 2, 9}
			}
			if tc.dns {
				dst = []byte{10, 0, 0, 53}
				port = 53
				payload = minimalDNSQuery()
			}
			if tc.v6 {
				// Host IPv6 reaches the rules. Direct uses the protected
				// uplink. The IPv4-only VPN never turns it into a bypass.
				src, target := tcpip.AddrFromSlice(net.ParseIP("fd58:6469:616c::1").To16()), tcpip.AddrFromSlice(net.ParseIP("2001:db8::9").To16())
				fake.injectInbound(buildUDP6Packet(src, target, 40000, port, payload))
				select {
				case <-guard:
					if !tc.directDefault {
						t.Fatal("IPv6 left through a direct socket")
					}
				case <-time.After(2 * time.Second):
					if tc.directDefault {
						t.Fatal("direct IPv6 socket missing")
					}
				}
				return
			}
			target := tcpip.AddrFromSlice(dst)
			fake.injectInbound(buildUDPPacket(tcpip.AddrFromSlice([]byte{10, 0, 0, 2}), target, 40000, port, payload))
			if tc.directDefault == tc.hit {
				waitForTunnelUDP(t, sess, target.String(), port, 4*time.Second)
				return
			}
			select {
			case <-guard:
			case <-sess.PayloadOutTLS:
				t.Fatal("direct traffic entered VPN")
			case <-time.After(4 * time.Second):
				t.Fatal("direct socket missing")
			}
		})
	}
}

func buildUDP6Packet(srcIP, dstIP tcpip.Address, srcPort, dstPort uint16, payload []byte) []byte {
	udpLen := header.UDPMinimumSize + len(payload)
	pkt := make([]byte, header.IPv6MinimumSize+udpLen)
	header.IPv6(pkt).Encode(&header.IPv6Fields{
		PayloadLength:     uint16(udpLen),
		TransportProtocol: header.UDPProtocolNumber,
		HopLimit:          64,
		SrcAddr:           srcIP,
		DstAddr:           dstIP,
	})
	udp := header.UDP(pkt[header.IPv6MinimumSize:])
	udp.Encode(&header.UDPFields{SrcPort: srcPort, DstPort: dstPort, Length: uint16(udpLen)})
	copy(pkt[header.IPv6MinimumSize+header.UDPMinimumSize:], payload)
	xsum := header.PseudoHeaderChecksum(header.UDPProtocolNumber, srcIP, dstIP, uint16(udpLen))
	xsum = checksum.Checksum(payload, xsum)
	udp.SetChecksum(^udp.CalculateChecksum(xsum))
	return pkt
}

func TestWintunPacketFetchesOnlyMissingRules(t *testing.T) {
	const domains = "https://rules.invalid/domains.srs"
	const ips = "https://rules.invalid/ips.srs"
	bundled := map[string][]byte{domains: encodeRuleSetBinary(t, []byte(`{"version":1,"rules":[{"domain_suffix":["example.com"]}]}`))}
	remote := encodeRuleSetBinary(t, []byte(`{"version":1,"rules":[{"ip_cidr":["192.0.2.0/24"]}]}`))
	p := config.Profile{
		ActiveScenarioID: "scene",
		Lines:            []config.Line{{ID: "vpn1", Name: "test", Type: config.LineTypeVPN, Enabled: true, VPNServer: "vpn.invalid"}},
		RuleSets: []config.RuleSet{
			{ID: "domains", Name: "domains", Enabled: true, Type: config.RuleSetTypeURL, URL: domains, Format: "binary"},
			{ID: "ips", Name: "ips", Enabled: true, Type: config.RuleSetTypeURL, URL: ips, Format: "binary"},
		},
		Scenarios: []config.Scenario{{ID: "scene", Name: "test", DefaultLineID: "direct",
			Bindings: []config.RuleBinding{{RuleSetID: "domains", LineID: "vpn1"}, {RuleSetID: "ips", LineID: "vpn1"}}}},
	}
	raw, _ := json.Marshal(p)
	if _, e := CompileWintunPacket(string(raw), t.TempDir(), "XDial-test", 1400, []string{"192.0.2.53"}, bundled, nil); e == nil {
		t.Fatal("missing rule set compiled without a fetcher")
	}
	var fetched []string
	cfg, e := CompileWintunPacket(string(raw), t.TempDir(), "XDial-test", 1400, []string{"192.0.2.53"}, bundled, func(url string, limit int64) ([]byte, error) {
		fetched = append(fetched, url)
		if url != ips || int64(len(remote)) > limit {
			return nil, errors.New("unexpected fetch")
		}
		return remote, nil
	})
	if e != nil || len(fetched) == 0 || slices.ContainsFunc(fetched, func(u string) bool { return u != ips }) {
		t.Fatal(e, fetched)
	}
	if strings.Contains(cfg, "https://") {
		t.Fatal("remote rule URL left in the packet config")
	}
}

// A proxy-only scene starts without AnyConnect: no session is borrowed and
// both direct and proxy traffic leave only through protected sockets.
func TestWintunPacketStandalone(t *testing.T) {
	const ips = "https://rules.invalid/ips.srs"
	resources := map[string][]byte{ips: encodeRuleSetBinary(t, []byte(`{"version":1,"rules":[{"ip_cidr":["198.51.100.0/24"]}]}`))}
	p := config.Profile{
		ActiveScenarioID: "scene",
		Lines:            []config.Line{{ID: "tj", Name: "tj", Type: config.LineTypeTrojan, Enabled: true, TrojanServer: "192.0.2.77", TrojanPort: 443, TrojanPassword: "synthetic-only"}},
		RuleSets:         []config.RuleSet{{ID: "ips", Name: "ips", Enabled: true, Type: config.RuleSetTypeURL, URL: ips, Format: "binary"}},
		Scenarios:        []config.Scenario{{ID: "scene", Name: "test", DefaultLineID: "direct", Bindings: []config.RuleBinding{{RuleSetID: "ips", LineID: "tj"}}}},
	}
	raw, _ := json.Marshal(p)
	cfg, e := CompileWintunPacket(string(raw), t.TempDir(), "XDial-test", 1400, []string{"192.0.2.53"}, resources, nil)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(cfg, `"type":"vpn"`) {
		t.Fatal("proxy-only scene compiled an AnyConnect outbound")
	}
	for _, tc := range []struct {
		name string
		dst  []byte
	}{{"direct", []byte{203, 0, 113, 9}}, {"proxy", []byte{198, 51, 100, 9}}} {
		t.Run(tc.name, func(t *testing.T) {
			fake := newFakeGVisorTun(1400)
			opened := false
			client := NewWintunStandalone(func(o *tun.Options, _ option.TunPlatformOptions) (tun.Tun, error) {
				if opened || o.Name != "XDial-test" || o.MTU != 1400 || o.AutoRoute || o.StrictRoute || o.DNSMode != tun.DNSModeDisabled {
					return nil, errors.New("unexpected tun settings")
				}
				opened = true
				return fake, nil
			})
			guard := make(blockedPacketSocket, 1)
			if e := client.SetSocketProtector(guard); e != nil {
				t.Fatal(e)
			}
			nics, err := net.Interfaces()
			if err != nil {
				t.Fatal(err)
			}
			for _, nic := range nics {
				if nic.Flags&net.FlagLoopback != 0 && nic.Flags&net.FlagUp != 0 {
					client.SetDefaultInterface(nic.Name, nic.Index)
					break
				}
			}
			if e := client.StartStandalone(cfg); e != nil || !opened || !client.IsRunning() {
				t.Fatal("standalone start", e)
			}
			defer client.Stop()
			fake.injectInbound(buildUDPPacket(tcpip.AddrFromSlice([]byte{172, 19, 0, 1}), tcpip.AddrFromSlice(tc.dst), 40000, 12345, []byte("test")))
			select {
			case <-guard:
			case <-time.After(4 * time.Second):
				t.Fatal("no protected socket")
			}
		})
	}
	// The stand-in never dials AnyConnect, so no credential path exists.
	client := NewWintunStandalone(func(*tun.Options, option.TunPlatformOptions) (tun.Tun, error) { return nil, errors.New("unused") })
	if e := client.StartResolved("vpn.invalid", "192.0.2.1", "", "", cfg); e == nil {
		client.Stop()
		t.Fatal("standalone engine dialed AnyConnect")
	}
}
