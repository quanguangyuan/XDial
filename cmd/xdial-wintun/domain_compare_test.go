package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/config"
	quic "github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
)

func domainFixture(target netip.Prefix, ipFirst bool) *config.Profile {
	p := scopedFixture()
	p.RuleSets[0].CIDRs = nil
	p.RuleSets[0].Domains = []string{"example.invalid"}
	p.RuleSets[1].CIDRs = []string{target.String()}
	b := p.Scenarios[0].Bindings
	b[0].LineID = "one"
	b[1].LineID = "direct"
	if ipFirst {
		b[0], b[1] = b[1], b[0]
	}
	return p
}

func TestDomainComparison(t *testing.T) {
	target := netip.MustParsePrefix("10.1.2.3/32")
	for _, ipFirst := range []bool{false, true} {
		p := domainFixture(target, ipFirst)
		if _, err := scopedRules(p, target, "test"); err == nil {
			t.Fatal("domain rule admitted for live use")
		}
		data, _ := json.Marshal(p)
		lib, err := config.NewProfileLibrary(string(data))
		if err != nil {
			t.Fatal(err)
		}
		c, err := projectLibrary(lib)
		if err != nil {
			t.Fatal(err)
		}
		for _, host := range []string{"example.invalid", "APP.EXAMPLE.INVALID.", "notexample.invalid"} {
			body, err := c.compareDomain(lib, c.active, host, "10.1.2.3", "")
			if err != nil {
				t.Fatal(err)
			}
			match := !ipFirst && host != "notexample.invalid"
			if !strings.Contains(body, "HTTP Host、TLS SNI") || !strings.Contains(body, "未识别到域名") || strings.Contains(body, "（域名后缀） → VPN") != match || !strings.Contains(body, "直连改为阻断") || strings.Contains(body, "invalid") || strings.Contains(body, "10.1.2.") {
				t.Fatal(body)
			}
		}
		for _, host := range []string{"", "example.invalid:443", "10.1.2.3", "https://app.invalid", "a.invalid b.invalid"} {
			if _, err := c.compareDomain(lib, c.active, host, "10.1.2.3", ""); err != errCompareInput {
				t.Fatal("invalid input accepted")
			}
		}
		if _, err := c.compareDomain(lib+" ", c.active, "example.invalid", "10.1.2.3", ""); err != errChanged {
			t.Fatal("stale snapshot accepted")
		}
	}
}

// Generate a synthetic first QUIC datagram entirely in memory. Only the
// opt-in isolated Windows lab sends the captured bytes to its test adapter.
type memoryPacket struct {
	ctx    context.Context
	cancel context.CancelFunc
	first  chan []byte
}

func (m *memoryPacket) LocalAddr() net.Addr {
	return &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 12345}
}
func (m *memoryPacket) ReadFrom([]byte) (int, net.Addr, error) {
	<-m.ctx.Done()
	return 0, nil, net.ErrClosed
}
func (m *memoryPacket) WriteTo(b []byte, _ net.Addr) (int, error) {
	select {
	case m.first <- append([]byte(nil), b...):
		m.cancel()
	default:
	}
	return len(b), nil
}
func (m *memoryPacket) Close() error { m.cancel(); return nil }
func (m *memoryPacket) SetReadDeadline(v time.Time) error {
	if !v.IsZero() {
		m.cancel()
	}
	return nil
}
func (m *memoryPacket) SetWriteDeadline(time.Time) error { return nil }
func (m *memoryPacket) SetDeadline(v time.Time) error    { return m.SetReadDeadline(v) }
func domainDatagram(t *testing.T, host string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	m := &memoryPacket{ctx, cancel, make(chan []byte, 1)}
	_, err := quic.Dial(ctx, m, m.LocalAddr(), &tls.Config{ServerName: host, NextProtos: []string{"h3"}, CurvePreferences: []tls.CurveID{tls.X25519}}, &quic.Config{InitialPacketSize: 1200})
	select {
	case b := <-m.first:
		var meta adapter.InboundContext
		if len(b) > 1300 || sniff.QUICClientHello(t.Context(), &meta, b) != nil || meta.Domain != host {
			t.Fatal("synthetic SNI missing", len(b))
		}
		return b
	default:
		t.Fatal("no initial packet", err)
		return nil
	}
}
func TestDomainSyntheticQUIC(t *testing.T) { domainDatagram(t, "app.example.invalid") }

// Only this test fixture adds packet sniffing. Never override the numeric
// destination or add name resolution when testing ordering.
func domainLabConfig(target netip.Prefix, name string, ipFirst bool) (string, error) {
	cfg, err := compileScope(domainFixture(target, ipFirst), target, name, true)
	if err != nil {
		return "", err
	}
	var doc, route editObject
	var rules []editObject
	if json.Unmarshal([]byte(cfg), &doc) != nil || json.Unmarshal(doc["route"], &route) != nil || json.Unmarshal(route["rules"], &rules) != nil || len(rules) != 2 {
		return "", errScopedRules
	}
	route["rules"] = editJSON(append([]editObject{{"action": editJSON("sniff"), "sniffer": editJSON([]string{"quic", "http", "tls"})}}, rules...))
	doc["route"] = editJSON(route)
	return string(editJSON(doc)), nil
}

func TestDomainFallbackWarning(t *testing.T) {
	target := netip.MustParsePrefix("10.1.2.3/32")
	for _, tc := range []struct{ domain, ip, want string }{
		{"one", "direct", "从走 VPN 变为阻断"},
		{"direct", "one", "从阻断变为走 VPN"},
		{"direct", "direct", "不影响此目标的出口"},
		{"one", "one", "不影响此目标的出口"},
		{"direct", "", "从阻断变为走 VPN"},
	} {
		p := domainFixture(target, false)
		sc := &p.Scenarios[0]
		sc.Bindings[0].LineID = tc.domain
		if tc.ip == "" {
			sc.Bindings = sc.Bindings[:1]
		} else {
			sc.Bindings[1].LineID = tc.ip
		}
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		lib, err := config.NewProfileLibrary(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		c, err := projectLibrary(lib)
		if err != nil {
			t.Fatal(err)
		}
		body, err := c.compareDomain(lib, c.active, "app.example.invalid", target.Addr().String(), "")
		if err != nil || !strings.Contains(body, tc.want) || strings.Contains(body, "example.invalid") || strings.Contains(body, "10.1.2.3") {
			t.Fatal(tc, body, err)
		}
		if _, err := scopedRules(p, target, "test"); err == nil {
			t.Fatal("live dial admitted a domain mapping")
		}
	}
}

func TestDomainSharedAddress(t *testing.T) {
	target := netip.MustParsePrefix("10.1.2.3/32")
	for _, broadFirst := range []bool{false, true} {
		p := domainFixture(target, false)
		p.RuleSets[1].CIDRs = nil
		p.RuleSets[1].Domains = []string{"blocked.example.invalid"}
		b := p.Scenarios[0].Bindings
		if !broadFirst {
			b[0], b[1] = b[1], b[0]
		}
		data, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		lib, err := config.NewProfileLibrary(string(data))
		if err != nil {
			t.Fatal(err)
		}
		c, err := projectLibrary(lib)
		if err != nil {
			t.Fatal(err)
		}
		compare := func(other string) (string, error) {
			return c.compareDomain(lib, c.active, "app.example.invalid", "10.1.2.3", other)
		}
		body, err := compare("blocked.example.invalid")
		if err != nil || strings.Contains(body, "invalid") || strings.Contains(body, "10.1.2.3") || !strings.Contains(body, "域名 A · ") || !strings.Contains(body, "域名 B · ") {
			t.Fatal(body, err)
		}
		if strings.Contains(body, "仅凭 IP 无法区分") == broadFirst || strings.Contains(body, "从阻断变为走 VPN") == broadFirst {
			t.Fatal(body)
		}
		for _, bad := range []string{"APP.EXAMPLE.INVALID.", "https://other.invalid", "127.0.0.1", "a.invalid, b.invalid"} {
			if _, err := compare(bad); err != errCompareInput {
				t.Fatal("invalid second domain accepted", err)
			}
		}
	}
}
