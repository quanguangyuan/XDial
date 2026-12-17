//go:build !windows

package libbox

import (
	"context"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
)

type countryTestRouter struct {
	adapter.DNSRouter
	transport adapter.DNSTransport
	addresses []netip.Addr
}

func (r countryTestRouter) Lookup(_ context.Context, host string, opts adapter.DNSQueryOptions) ([]netip.Addr, error) {
	if host != "r.inews.qq.com" || opts.Transport != r.transport || opts.Strategy != C.DomainStrategyAsIS || !opts.DisableCache {
		return nil, fmt.Errorf("wrong bootstrap DNS options")
	}
	return r.addresses, nil
}

type countryTestOutbound struct {
	adapter.Outbound
	target string
}

func (o countryTestOutbound) DialContext(ctx context.Context, network string, dest M.Socksaddr) (net.Conn, error) {
	if dest.Addr != netip.MustParseAddr("2001:db8::2") || dest.Port != 443 {
		return nil, fmt.Errorf("unreachable address")
	}
	return (&net.Dialer{}).DialContext(ctx, network, o.target)
}

func TestAndroidCountryIPv6Direct(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("_t") == "" || r.Header.Get("Cache-Control") != "no-cache" {
			t.Error("missing cache isolation")
		}
		fmt.Fprint(w, `{"ret":0,"country":"日本"}`)
	}))
	defer server.Close()
	pool := x509.NewCertPool()
	pool.AddCert(server.Certificate())
	transport := newFakeMobileDNSTransport("direct")
	for _, answers := range [][]string{{"2001:db8::2"}, {"192.0.2.1", "2001:db8::2"}, {"2001:db8::1", "2001:db8::2"}} {
		router := countryTestRouter{transport: transport}
		for _, ip := range answers {
			router.addresses = append(router.addresses, netip.MustParseAddr(ip))
		}
		b := androidBootstrap{router: router, transport: transport, outbound: countryTestOutbound{target: server.Listener.Addr().String()}}
		ctx := service.ContextWith[adapter.CertificateStore](context.Background(), &outboundTLSProbeTestCertificateStore{pool: pool})
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		body, err := b.fetchCountry(ctx, outboundAddressProbeEndpoint{url: server.URL, destination: M.ParseSocksaddrHostPortStr("r.inews.qq.com", "443"), lineResolved: true})
		cancel()
		if err != nil {
			t.Fatalf("%v: %v", answers, err)
		}
		if code, err := parseAndroidTencentCountry(body); err != nil || code != "JP" {
			t.Fatalf("%v: %q %v", answers, code, err)
		}
	}
}
