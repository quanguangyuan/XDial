package main

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"strings"
	"testing"

	"sslcon/session"
)

func TestSystemDNSCounters(t *testing.T) {
	s := &session.ConnSession{VPNAddress: "10.0.0.9", MTU: 1399, DNS: []string{"10.0.0.53"}}
	p, err := planSystem(s, netip.MustParseAddr("127.0.0.1"), nil)
	if err != nil {
		t.Fatal(err)
	}
	var m systemDNSStats
	if !strings.Contains(m.summary(), "尚未") {
		t.Fatal("invented initial query")
	}
	packet := func(in bool) []byte {
		b := make([]byte, 46)
		b[0] = 0x46
		b[9] = 17
		binary.BigEndian.PutUint16(b[2:], uint16(len(b)))
		local, remote := 12, 16
		if in {
			local, remote = 16, 12
			b[25] = 53
			b[34] = 0x80
		} else {
			b[27] = 53
		}
		copy(b[local:], p.local.AsSlice())
		copy(b[remote:], p.dns[0].AsSlice())
		b[29] = 22
		b[37] = 1
		return b
	}
	observe := func(b []byte, in bool) {
		if p.accepts(b, in) {
			m.observe(p, b, in)
		}
	}
	observe(packet(false), false)
	observe(packet(true), true)
	fail := packet(true)
	fail[35] = 3
	observe(fail, true)
	for _, index := range []int{6, 7, 9, 19, 27, 29, 34, 37} {
		b := packet(false)
		b[index] ^= 1
		if index == 34 {
			b[index] = 128
		}
		observe(b, false)
	}
	for n := 24; n < 44; n++ {
		b := packet(true)[:n]
		b[3] = byte(n)
		observe(b, true)
	}
	if m.queries.Load() != 1 || m.replies.Load() != 2 || m.failures.Load() != 1 || !strings.Contains(m.summary(), "错误 1") {
		t.Fatal(m.summary())
	}
}

func TestSystemPlanReasons(t *testing.T) {
	for _, tc := range []struct {
		edit func(*session.ConnSession)
		want error
	}{
		{func(s *session.ConnSession) { s.DNS = nil }, errSystemDNS},
		{func(s *session.ConnSession) { s.SplitInclude = []string{"10.1.0.0/16"} }, errSystemScope},
		{func(s *session.ConnSession) { s.VPNAddress = "10.1.0.5" }, errSystemConflict},
		{func(s *session.ConnSession) { s.DynamicSplitTunneling = true }, errSystemDynamic},
		{func(s *session.ConnSession) { s.SplitInclude = []string{"invalid"} }, errSystemPlan},
	} {
		s := &session.ConnSession{VPNAddress: "10.0.0.9", MTU: 1399, DNS: []string{"10.0.0.53"}}
		tc.edit(s)
		if _, e := planSystem(s, netip.MustParseAddr("127.0.0.1"), []netip.Prefix{netip.MustParsePrefix("10.1.0.0/16")}); !errors.Is(e, tc.want) {
			t.Fatalf("got %v, want %v", e, tc.want)
		}
	}
}
