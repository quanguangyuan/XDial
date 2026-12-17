//go:build with_gvisor && !windows && !android && !ios

package libbox

import (
	"encoding/json"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/config"
	"github.com/sagernet/gvisor/pkg/tcpip"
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
		name                    string
		directDefault, dns, hit bool
	}{
		{"domain-direct", false, true, true}, {"ip-direct", false, false, true}, {"default-vpn", false, false, false},
		{"domain-vpn", true, true, true}, {"ip-vpn", true, false, true}, {"default-direct", true, false, false},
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
			cfg, e := CompileWintunPacket(string(raw), t.TempDir(), "XDial-test", 1400, []string{"192.0.2.53"}, resources)
			if e != nil {
				t.Fatal(e)
			}
			fake := newFakeGVisorTun(1400)
			sess := newFakeConnSession()
			sess.VPNAddress = "10.0.0.2"
			sess.MTU = 1400
			defer close(sess.CloseChan)
			client := NewWintunPacketSession(sess, []string{"10.0.0.53"}, func([]byte, bool) bool { return true }, func(o *tun.Options, _ option.TunPlatformOptions) (tun.Tun, error) {
				if o.Name != "XDial-test" || o.MTU != 1400 || o.AutoRoute || o.StrictRoute || o.DNSMode != tun.DNSModeDisabled || len(o.Inet6Address) != 0 {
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
