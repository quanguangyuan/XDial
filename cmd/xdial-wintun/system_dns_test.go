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
	s := &session.ConnSession{VPNAddress: "10.0.0.9", MTU: 1399, DNS: []string{"10.0.0.53", "10.0.0.53", "10.0.0.9", "10.0.0.17", "10.0.0.129", "10.0.0.222"}}
	p, err := planSystem(s, netip.MustParseAddr("127.0.0.1"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.dns) != 3 || p.dns[1].String() != "10.0.0.17" {
		t.Fatal("resolver ordering")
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
	for _, addr := range []string{"10.0.0.17", "10.0.0.222"} {
		ip := netip.MustParseAddr(addr)
		q, r := packet(false), packet(true)
		copy(q[16:20], ip.AsSlice())
		copy(r[12:16], ip.AsSlice())
		observe(q, false)
		observe(r, true)
	}
	got := m.details(p)
	for _, want := range []string{
		"DNS 1　10.0.0.53 → 10.0.0.32/27\r\n查询 1 · 回复 2 · 错误 1",
		"DNS 2　10.0.0.17 → 10.0.0.16/28\r\n查询 1 · 回复 1 · 错误 0",
		"DNS 3　10.0.0.129 → 10.0.0.128/25\r\n查询 0 · 回复 0 · 错误 0",
	} {
		if !strings.Contains(got, want) {
			t.Fatal(got)
		}
	}
	if strings.Contains(got, "10.0.0.222") || m.queries.Load() != 2 || m.replies.Load() != 3 || m.failures.Load() != 1 {
		t.Fatal("counted unconfigured resolver")
	}
	// Server two gets all 16 base RCODE values with and without TC.
	// The 32 replies include 30 errors and 16 truncated responses.
	for code := 0; code < 16; code++ {
		for _, tc := range []byte{0, 2} {
			b := packet(true)
			copy(b[12:16], p.dns[1].AsSlice())
			b[34] |= tc
			b[35] = byte(code)
			observe(b, true)
		}
	}
	counts := &m.byServer[1]
	if counts.replies.Load() != 33 || counts.failures.Load() != 30 || counts.truncated.Load() != 16 || counts.nameError.Load() != 2 || counts.serverFailure.Load() != 2 || counts.refused.Load() != 2 || counts.otherError.Load() != 24 {
		t.Fatal(m.details(p))
	}
	if m.truncated.Load() != 16 || m.failures.Load() != 31 || m.byServer[0].truncated.Load() != 0 || m.byServer[0].nameError.Load() != 1 || m.byServer[2].failures.Load() != 0 {
		t.Fatal("counter scope")
	}
	if !strings.Contains(m.details(p), "错误 30 · 截断 16\r\n域名不存在 2 · 服务器失败 2\r\n拒绝 2 · 其他错误 24") {
		t.Fatal(m.details(p))
	}
	if strings.Contains(new(systemDNSStats).details(p), "查询 1") {
		t.Fatal("counter carried to next session")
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
