//go:build windows || (linux && !android && xdial_wintun_engine)

package libbox

import (
	"encoding/json"
	"errors"
	"sync/atomic"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/engine"
	tun "github.com/sagernet/sing-tun"
	"sslcon/session"
)

// WintunPacketIPv6 is the fixed ULA prefix of the Windows packet inbound.
const WintunPacketIPv6 = "fd58:6469:616c::1/126"

// CompileWintunPacket uses the packet compiler and shared Apple resource
// validation. The caller supplies a fresh session directory. Bundled
// resources win; a rule set missing from them is fetched only through the
// caller's fetcher, and never when fetch is nil.
func CompileWintunPacket(profile, dir, name string, mtu int, dns []string, resources map[string][]byte, fetch func(string, int64) ([]byte, error)) (string, error) {
	generated, e := generatePacketTunnelConfigWithFetcher(profile, dir, func(p *config.Profile) ([]byte, error) {
		return config.GenerateSingBoxAndroid(p, dir, dns)
	}, func(url string, limit int64) ([]byte, error) {
		data := resources[url]
		if len(data) == 0 && fetch != nil {
			return fetch(url, limit)
		}
		if len(data) == 0 || int64(len(data)) > limit {
			return nil, errors.New("missing bundled rule set")
		}
		return data, nil
	})
	if e != nil {
		return "", e
	}
	var doc map[string]json.RawMessage
	var in []map[string]any
	if json.Unmarshal([]byte(generated), &doc) != nil || json.Unmarshal(doc["inbounds"], &in) != nil || len(in) != 1 || in[0]["type"] != "tun" || in[0]["stack"] != "gvisor" {
		return "", errors.New("invalid packet inbound")
	}
	in[0]["interface_name"] = name
	in[0]["mtu"] = mtu
	in[0]["auto_route"] = false
	in[0]["dns_mode"] = tun.DNSModeDisabled
	// The IPv6 address lets the host's IPv6 reach the rules instead of
	// bypassing them. The VPN bridge itself remains IPv4-only.
	in[0]["address"] = []string{"198.18.0.1/30", WintunPacketIPv6}
	doc["inbounds"], _ = json.Marshal(in)
	result, e := json.Marshal(doc)
	return string(result), e
}

// The interactive worker owns the authenticated transport and closes it
// after the routing engine has released its bridge. Never replay credentials.
type borrowedWintunVPN struct {
	dns     []string
	allowed func([]byte, bool) bool
	s       *session.ConnSession
	used    atomic.Bool
}

func (v *borrowedWintunVPN) Connect(_ engine.VPNConfig) (*engine.VPNInfo, error) {
	if v.s == nil || v.allowed == nil || !v.used.CompareAndSwap(false, true) {
		return nil, errors.New("session unavailable")
	}
	return &engine.VPNInfo{VPNAddress: v.s.VPNAddress, MTU: v.s.MTU, DNS: v.dns}, nil
}
func (v *borrowedWintunVPN) packetAllowed(data []byte, inbound bool) bool {
	return v.allowed(data, inbound)
}
func (v *borrowedWintunVPN) Session() *session.ConnSession { return v.s }
func (v *borrowedWintunVPN) Disconnect()                   {}

// NewWintunPacketSession borrows the worker transport for one engine lifetime.
func NewWintunPacketSession(s *session.ConnSession, dns []string, allowed func([]byte, bool) bool, open TunOpener) *Libbox {
	l := New(nil)
	l.vpn = &borrowedWintunVPN{s: s, dns: dns, allowed: allowed}
	l.SetTunOpener(open)
	return l
}

// noWintunVPN stands in for the AnyConnect client of a proxy-only scene.
// It never dials, so no credential can be requested or replayed.
type noWintunVPN struct{}

func (noWintunVPN) Connect(engine.VPNConfig) (*engine.VPNInfo, error) {
	return nil, errors.New("no AnyConnect session in a proxy-only scene")
}
func (noWintunVPN) Session() *session.ConnSession { return nil }
func (noWintunVPN) Disconnect()                   {}

// NewWintunStandalone runs a scene without AnyConnect. Start it only with
// StartStandalone; direct and proxy outbounds own their sockets.
func NewWintunStandalone(open TunOpener) *Libbox {
	l := New(nil)
	l.vpn = noWintunVPN{}
	l.SetTunOpener(open)
	return l
}
