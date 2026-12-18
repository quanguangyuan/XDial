package main

import (
	"encoding/binary"
	"encoding/json"
	"net/netip"
	"testing"
)

func v6Packet(src, dst string, payload int) []byte {
	b := make([]byte, 40+payload)
	b[0] = 6 << 4
	binary.BigEndian.PutUint16(b[4:], uint16(payload))
	b[6] = 6 // TCP
	s, d := netip.MustParseAddr(src).As16(), netip.MustParseAddr(dst).As16()
	copy(b[8:24], s[:])
	copy(b[24:40], d[:])
	return b
}

func TestIPv6CaptureFilter(t *testing.T) {
	_, p := leaseFixture(t)
	local := v6Local.String()
	out := v6Packet(local, "2001:db8::10", 20)
	in := v6Packet("2001:db8::10", local, 20)
	if p.accepts(out, false) || p.accepts(in, true) {
		t.Fatal("IPv6 accepted without capture")
	}
	p.v6 = true
	if !p.accepts(out, false) || !p.accepts(in, true) {
		t.Fatal("captured IPv6 rejected")
	}
	for name, b := range map[string][]byte{
		"foreign source":  v6Packet("2001:db8::99", "2001:db8::10", 20),
		"link-local peer": v6Packet(local, "fe80::1", 20),
		"multicast peer":  v6Packet(local, "ff02::1", 20),
		"mapped IPv4":     v6Packet(local, "::ffff:192.0.2.1", 20),
		"loopback":        v6Packet(local, "::1", 20),
		"length mismatch": append(v6Packet(local, "2001:db8::10", 20), 0),
		"oversized":       v6Packet(local, "2001:db8::10", p.mtu),
	} {
		if p.accepts(b, false) {
			t.Fatal(name, "accepted")
		}
	}
	// The direction matters: an outbound frame is not a valid inbound one.
	if p.accepts(out, true) {
		t.Fatal("reversed direction accepted")
	}
	p.mtu = 1200
	if p.captureV6() || p.accepts(v6Packet(local, "2001:db8::10", 20), false) {
		t.Fatal("IPv6 below minimum MTU")
	}
}

func TestIPv6LeaseAgreement(t *testing.T) {
	f, p := leaseFixture(t)
	p.v6 = true
	f.IPv6, f.Digest = true, planDigest(p)
	b, _ := json.Marshal(f)
	got, e := checkFacts(b, nil)
	if e != nil || !got.v6 || planDigest(got) != planDigest(p) {
		t.Fatal("IPv6 lease disagreement", e)
	}
	// A worker cannot flip capture on without the digest agreeing.
	f.IPv6 = false
	b, _ = json.Marshal(f)
	if _, e = checkFacts(b, nil); e == nil {
		t.Fatal("digest ignored IPv6")
	}
	// IPv6 capture is only for the routed internet packet mode.
	f.IPv6, f.Internet = true, false
	b, _ = json.Marshal(f)
	if _, e = checkFacts(b, nil); e == nil {
		t.Fatal("IPv6 without internet mode")
	}
}
