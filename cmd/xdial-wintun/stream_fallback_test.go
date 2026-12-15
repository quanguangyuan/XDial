package main

import (
	"bytes"
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
	"github.com/sagernet/sing/common/buf"
)

var fallbackCases = []string{"http-split", "tls-split", "http-incomplete", "tls-incomplete", "tcp-opaque"}

// End the first write inside the actual name. The incomplete cases withhold
// the rest while the writer remains open, so EOF cannot end detection early.
func streamParts(t *testing.T, mode string) [][]byte {
	t.Helper()
	if mode == "tcp-opaque" {
		return [][]byte{{0xff, 0x00, 0x7f, 0x03, 0x01, 0x0d, 0x0a}}
	}
	payload, host := streamPayload(t, mode)
	if !strings.HasSuffix(mode, "-split") && !strings.HasSuffix(mode, "-incomplete") {
		return [][]byte{payload}
	}
	offset := bytes.Index(payload, []byte(host))
	if offset < 0 || len(host) < 5 {
		t.Fatal("missing name in synthetic stream")
	}
	cut := offset + 4
	if strings.HasSuffix(mode, "-incomplete") {
		return [][]byte{payload[:cut]}
	}
	return [][]byte{payload[:cut], payload[cut:]}
}

func TestStreamFallback(t *testing.T) {
	target := netip.MustParsePrefix("10.1.2.3/32")
	cfg, err := compileScope(domainFixture(target, false), target, "test", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range fallbackCases {
		t.Run(mode, func(t *testing.T) {
			parts := streamParts(t, mode)
			reader, writer := net.Pipe()
			defer reader.Close()
			defer writer.Close()
			if err := writer.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			sent := make(chan error, 1)
			go func() {
				for _, part := range parts {
					if _, err := writer.Write(part); err != nil {
						sent <- err
						return
					}
				}
				sent <- nil
			}()
			var meta adapter.InboundContext
			meta.Destination.Addr = target.Addr()
			data := buf.New()
			defer data.Release()
			timeout := time.Second
			if strings.HasSuffix(mode, "-incomplete") {
				timeout = 80 * time.Millisecond
			}
			err := sniff.PeekStream(t.Context(), &meta, reader, nil, data, timeout, sniff.HTTPHost, sniff.TLSClientHello)
			if e := <-sent; e != nil || !bytes.Equal(data.Bytes(), bytes.Join(parts, nil)) {
				t.Fatal("incomplete capture", e, err)
			}
			if len(parts) == 2 {
				if err != nil || meta.Domain != "app.example.invalid" {
					t.Fatal("name not recovered", err)
				}
			} else if err == nil || meta.Domain != "" {
				t.Fatal("unrecognized stream yielded metadata", err)
			}
			if strings.HasSuffix(mode, "-incomplete") && !errors.Is(err, sniff.ErrNeedMoreData) {
				t.Fatal("unexpected incomplete-stream error", err)
			}
			result, err := matchPreview(cfg, target, 2, meta.Domain)
			if err != nil || result.vpn != (len(parts) == 2) || meta.Destination.Addr != target.Addr() {
				t.Fatal(result, err)
			}
		})
	}
}
