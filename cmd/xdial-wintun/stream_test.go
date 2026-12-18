package main

import (
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
)

// Capture only the first record. A numeric ServerName omits SNI without
// disabling verification or opening a network connection.
func streamHello(t *testing.T, host string) []byte {
	t.Helper()
	if host == "" {
		host = "192.0.2.1"
	}
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	if err := b.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	client := tls.Client(a, &tls.Config{ServerName: host, CurvePreferences: []tls.CurveID{tls.X25519}})
	go func() { defer a.Close(); _ = client.HandshakeContext(t.Context()) }()
	var h [5]byte
	if _, err := io.ReadFull(b, h[:]); err != nil {
		t.Fatal(err)
	}
	packet := make([]byte, 5+int(binary.BigEndian.Uint16(h[3:])))
	copy(packet, h[:])
	if _, err := io.ReadFull(b, packet[5:]); err != nil {
		t.Fatal(err)
	}
	return packet
}

func streamPayload(t *testing.T, mode string) ([]byte, string) {
	t.Helper()
	host := "app.example.invalid"
	switch {
	case strings.HasSuffix(mode, "-absent"):
		host = ""
	case strings.HasSuffix(mode, "-miss"):
		host = "notexample.invalid"
	}
	if strings.HasPrefix(mode, "tls-") {
		return streamHello(t, host), host
	}
	if host == "" {
		return []byte("GET / HTTP/1.0\r\n\r\n"), host
	}
	return []byte("GET / HTTP/1.1\r\nHost: " + host + ":12345\r\n\r\n"), host
}

var streamCases = []string{"http-first", "http-ip-first", "http-absent", "http-miss", "tls-first", "tls-ip-first", "tls-absent", "tls-miss"}

func TestStreamRouting(t *testing.T) {
	target := netip.MustParsePrefix("10.1.2.3/32")
	for _, mode := range streamCases {
		t.Run(mode, func(t *testing.T) {
			payload, host := streamPayload(t, mode)
			proto, order, _ := strings.Cut(mode, "-")
			read := sniff.HTTPHost
			if proto == "tls" {
				read = sniff.TLSClientHello
			}
			var meta adapter.InboundContext
			meta.Destination.Addr = target.Addr()
			if err := read(t.Context(), &meta, bytes.NewReader(payload)); err != nil || meta.Protocol != proto || meta.Domain != host || meta.Destination.Addr != target.Addr() {
				t.Fatal("unexpected stream metadata", err, meta.Protocol, meta.Domain)
			}
			p := domainFixture(target, order == "ip-first")
			cfg, err := compileScope(p, target, "test", true)
			if err != nil {
				t.Fatal(err)
			}
			got, err := previewWithName(cfg, target, 2, meta.Domain)
			want := "命中第 2 条映射 → 直连改为阻断"
			switch order {
			case "ip-first":
				want = "命中第 1 条映射 → 直连改为阻断"
			case "first":
				want = "命中第 1 条映射（域名后缀） → VPN"
			}
			if err != nil || got != want {
				t.Fatal(got, err)
			}
		})
	}
}
