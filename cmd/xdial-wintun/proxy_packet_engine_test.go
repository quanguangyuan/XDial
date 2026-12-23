//go:build with_gvisor && (windows || (linux && !android && xdial_wintun_engine))

package main

import (
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/libbox"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
)

func TestWintunProxyPacketEngine(t *testing.T) {
	p := config.Profile{ActiveScenarioID: "scene", Lines: []config.Line{{ID: "tj", Name: "proxy", Type: config.LineTypeTrojan, Enabled: true, TrojanServer: "192.0.2.77", TrojanPort: 443, TrojanPassword: "synthetic-only"}}, Scenarios: []config.Scenario{{ID: "scene", Name: "test", DefaultLineID: "tj"}}}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := libbox.CompileWintunPacket(string(raw), t.TempDir(), "XDial-test", 1400, []string{"192.0.2.53"}, nil, nil)
	if err != nil || strings.Contains(cfg, "\"type\":\"vpn\"") {
		t.Fatal("proxy configuration", err)
	}
	opened := false
	open := func(o *tun.Options, _ option.TunPlatformOptions) (tun.Tun, error) {
		opened = true
		if o.Name != "XDial-test" || o.MTU != 1400 || o.AutoRoute || o.StrictRoute || o.DNSMode != tun.DNSModeDisabled {
			t.Error("unexpected adapter settings")
		}
		return nil, errors.New("offline test stops at TUN open")
	}
	// Match runPacket's default interface without using a physical adapter.
	nics, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	var loop net.Interface
	for _, nic := range nics {
		if nic.Flags&net.FlagLoopback != 0 && nic.Flags&net.FlagUp != 0 {
			loop = nic
			break
		}
	}
	if loop.Index == 0 {
		t.Fatal("loopback interface unavailable")
	}
	client := newProxyPacketEngine(open)
	client.SetDefaultInterface(loop.Name, loop.Index)
	if err := client.StartStandalone(cfg); err == nil || !opened {
		t.Fatalf("did not reach offline opener: %v", err)
	}
	opened = false
	client = newProxyPacketEngine(open)
	client.SetDefaultInterface(loop.Name, loop.Index)
	if err := client.StartResolved("vpn.invalid", "192.0.2.1", "", "", cfg); err == nil || opened {
		t.Fatal("VPN allowed without a borrowed session")
	}
}
