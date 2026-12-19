//go:build !windows

package libbox

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	mDNS "github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
)

func TestLineHealthSlidingWindow(t *testing.T) {
	var h lineHealth
	now := time.Unix(1000, 0)
	for i, err := range []error{nil, errMobileDNSTimeout, errMobileDNSTimeout, nil, errMobileDNSTimeout, errMobileDNSTimeout} {
		if h.sample(now, 250*time.Millisecond, err) != (i == 5) {
			t.Fatalf("wrong trigger at sample %d", i)
		}
	}
	h.state = "slow"
	if h.sample(now.Add(16*time.Second), time.Second, errMobileDNSTimeout) {
		t.Fatal("stale timeouts counted")
	}
	h.sample(now.Add(17*time.Second), 50*time.Millisecond, nil)
	h.sample(now.Add(17*time.Second), 50*time.Millisecond, nil)
	if h.state != "" {
		t.Fatal("successes did not clear warning")
	}
	stats := h.stats.recent(now.Add(60*time.Second), 60)
	if stats.Queries != 3 || stats.Timeouts != 1 || stats.Latency[0] != 2 {
		t.Fatalf("minute window: %+v", stats)
	}
}

func TestLineHealthProof(t *testing.T) {
	timeout := context.DeadlineExceeded
	for _, tc := range []struct {
		p       lineProof
		passive bool
		want    string
	}{
		{lineProof{}, true, ""},
		{lineProof{direct: timeout}, true, ""},
		{lineProof{direct: timeout, dns: timeout, vpn: timeout}, true, "waiting"},
		{lineProof{dns: timeout}, true, "unavailable"},
		{lineProof{dns: timeout}, false, "slow"},
		{lineProof{dns: timeout, vpn: timeout}, false, "unavailable"},
		{lineProof{vpn: errors.New("TLS")}, true, "slow"},
	} {
		if got := tc.p.verdict(tc.passive); got != tc.want {
			t.Errorf("%+v: got %q", tc, got)
		}
	}
}

func TestLineHealthHTTPSReachability(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || r.URL.RequestURI() != "/" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	pool := x509.NewCertPool()
	pool.AddCert(server.Certificate())
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	ctx = service.ContextWith[adapter.CertificateStore](ctx, &outboundTLSProbeTestCertificateStore{pool: pool})
	out := &addressTestOutbound{tag: "direct", target: server.Listener.Addr().String()}
	ep := outboundAddressProbeEndpoint{
		url: server.URL, destination: M.ParseSocksaddr("192.0.2.20:443"), reachabilityOnly: true,
	}
	if ip, err := probeOutboundAddress(ctx, out, ep, 1); err != nil || ip != "" || !out.dialed {
		t.Fatalf("HEAD reachability: ip=%q err=%v dialed=%v", ip, err, out.dialed)
	}
}

func TestLineHealthDirectFallback(t *testing.T) {
	for _, tc := range []struct {
		name       string
		backupOK   bool
		wantRounds int32
	}{
		{"alternate reachable", true, 2},
		{"both unreachable", false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Pause the second login so post-recovery checks cannot affect counts.
			hold := make(chan struct{})
			client := &gatedRecoveryVPNClient{hold: map[int]chan struct{}{2: hold}}
			l, cb := startGatedAnyConnect(t, client)
			defer close(hold)
			var primary, backup, vpn atomic.Int32
			l.probeOutboundAddressFunc = func(ctx context.Context, out adapter.Outbound, ep outboundAddressProbeEndpoint, remaining int) (string, error) {
				switch out.Tag() + "/" + ep.destination.Addr.String() {
				case "direct/1.1.1.1":
					if remaining != 2 {
						t.Error("no budget reserved for fallback")
					}
					primary.Add(1)
				case "direct/223.5.5.5":
					if !ep.reachabilityOnly || ep.url != "https://223.5.5.5/" || remaining != 1 {
						t.Error("expected a fixed HTTPS reachability check with the remaining budget")
					}
					if backup.Add(1) != primary.Load() || ctx.Err() != nil {
						t.Error("fallback missing a fresh primary attempt or live context")
					}
					if tc.backupOK {
						return "", nil
					}
				case "vpn/1.1.1.1":
					vpn.Add(1)
				default:
					t.Errorf("unexpected probe on %s to %s", out.Tag(), ep.destination)
				}
				return "", context.DeadlineExceeded
			}
			line := l.anyConnectLine
			r := line.dns
			r.query = func(context.Context, netip.Addr, []byte, *mDNS.Msg) (*mDNS.Msg, error) {
				return nil, errMobileDNSTimeout
			}
			for range 3 {
				line.observeDNS(r, time.Second, errMobileDNSTimeout)
			}
			if tc.backupOK {
				eventually(t, "reconnect after two proofs", func() bool { return client.count() == 2 })
			} else {
				eventually(t, "waiting for direct connectivity", func() bool { return cb.has(`"health":"waiting"`) })
				if client.count() != 1 {
					t.Fatal("reconnected without direct connectivity")
				}
			}
			if primary.Load() != tc.wantRounds || backup.Load() != tc.wantRounds || vpn.Load() != tc.wantRounds {
				t.Fatalf("expected %d rounds, got primary=%d backup=%d vpn=%d", tc.wantRounds, primary.Load(), backup.Load(), vpn.Load())
			}
		})
	}
}

// A primary target that never answers must not consume the whole direct
// budget: the real fetchOutboundProbe has to leave time for the fallback.
type stallingPrimaryOutbound struct {
	adapter.Outbound
	target                   string
	primaryDuration          atomic.Int64
	backupDialed             atomic.Bool
	backupHadRemainingBudget atomic.Bool
}

func (o *stallingPrimaryOutbound) Tag() string { return "direct" }

func (o *stallingPrimaryOutbound) DialContext(ctx context.Context, network string, target M.Socksaddr) (net.Conn, error) {
	switch target.Addr.String() {
	case "1.1.1.1":
		start := time.Now()
		<-ctx.Done()
		o.primaryDuration.Store(int64(time.Since(start)))
		return nil, ctx.Err()
	case "223.5.5.5":
		o.backupDialed.Store(true)
		deadline, ok := ctx.Deadline()
		o.backupHadRemainingBudget.Store(ok && ctx.Err() == nil && time.Until(deadline) > 500*time.Millisecond)
		return (&net.Dialer{}).DialContext(ctx, network, o.target)
	}
	return nil, errors.New("unexpected direct target")
}

func TestLineHealthDirectFallbackSharesRealBudget(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	pool := x509.NewCertPool()
	pool.AddCert(server.Certificate())

	hold := make(chan struct{})
	client := &gatedRecoveryVPNClient{hold: map[int]chan struct{}{2: hold}}
	l, _ := startGatedAnyConnect(t, client)
	defer close(hold)
	direct := &stallingPrimaryOutbound{target: server.Listener.Addr().String()}
	l.probeOutboundAddressFunc = func(ctx context.Context, out adapter.Outbound, ep outboundAddressProbeEndpoint, remaining int) (string, error) {
		if out.Tag() == "vpn" {
			return "", context.DeadlineExceeded
		}
		// Use the real probe over a stalling Direct; only the fallback URL is
		// redirected to the local TLS server so its certificate verifies.
		if ep.reachabilityOnly {
			ep.url = server.URL
		}
		ctx = service.ContextWith[adapter.CertificateStore](ctx, &outboundTLSProbeTestCertificateStore{pool: pool})
		return probeOutboundAddress(ctx, direct, ep, remaining)
	}
	line := l.anyConnectLine
	r := line.dns
	r.query = func(context.Context, netip.Addr, []byte, *mDNS.Msg) (*mDNS.Msg, error) {
		return nil, errMobileDNSTimeout
	}
	for range 3 {
		line.observeDNS(r, time.Second, errMobileDNSTimeout)
	}
	// Two proofs, each spending half of Direct's budget on the stalled primary.
	for deadline := time.Now().Add(10 * time.Second); client.count() != 2; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for reconnect after fallback proof")
		}
	}
	if !direct.backupDialed.Load() || !direct.backupHadRemainingBudget.Load() {
		t.Fatalf("fallback starved: dialed=%v budget=%v", direct.backupDialed.Load(), direct.backupHadRemainingBudget.Load())
	}
	if d := time.Duration(direct.primaryDuration.Load()); d > 2500*time.Millisecond {
		t.Fatalf("primary used %v of the shared 4s budget", d)
	}
}

func TestLineHealthDNSBackoffKeepsTransportRecoveryAvailable(t *testing.T) {
	line := &anyConnectLineRuntime{dns: &enterpriseResolver{}}
	ctx := t.Context()
	h := &line.health
	h.ctx = ctx
	dnsOnly := lineProof{dns: errMobileDNSTimeout}
	brokenTransport := lineProof{vpn: context.DeadlineExceeded, dns: errMobileDNSTimeout}
	now := time.Now()
	for _, delay := range []time.Duration{2, 4, 5, 5} {
		h.noteDNSRepairFailure(now)
		if h.dnsRetryAfter.Sub(now) != delay*time.Minute {
			t.Fatalf("unexpected DNS delay %v", h.dnsRetryAfter.Sub(now))
		}
		if line.setHealth(ctx, line.dns, "unavailable", &dnsOnly) || h.state != "unavailable" {
			t.Fatal("repeated a DNS-only repair or hid the failed verdict")
		}
		if !line.setHealth(ctx, line.dns, "unavailable", &brokenTransport) {
			t.Fatal("DNS backoff suppressed transport recovery")
		}
		now = h.dnsRetryAfter
	}
	h.dnsRetryAfter = time.Now().Add(-time.Second)
	if !line.setHealth(ctx, line.dns, "unavailable", &dnsOnly) {
		t.Fatal("expired cooldown prevented recovery")
	}
	h.noteDNSRepairFailure(now)
	if !line.setHealth(ctx, line.dns, "", &lineProof{}) || !h.dnsRetryAfter.IsZero() || h.dnsRetryDelay != 0 {
		t.Fatal("healthy probe did not clear DNS backoff")
	}
	h.noteDNSRepairFailure(now)
	h.sample(now, time.Millisecond, nil)
	if h.dnsRetryAfter.IsZero() {
		t.Fatal("one response prematurely cleared the cooldown")
	}
	h.sample(now.Add(time.Second), time.Millisecond, nil)
	if !h.dnsRetryAfter.IsZero() || h.dnsRetryDelay != 0 {
		t.Fatal("two business DNS successes did not reset the backoff")
	}
}

func TestLineHealthPublishesOnlyClassifiedProbeResults(t *testing.T) {
	cb := &gateTestCallback{}
	l := New(cb)
	line := &anyConnectLineRuntime{}
	ctx := t.Context()
	line.health.ctx, line.health.state = ctx, "unavailable"
	l.running, l.anyConnectLine = true, line
	l.publishHealth(ctx, line, "dns-timeout", true, &lineProof{
		vpn: errors.New("internal.example 192.0.2.1"), dns: errMobileDNSTimeout,
	})
	if !cb.has("direct_probe\":\"ok") || !cb.has("tunnel_probe\":\"failed") || !cb.has("dns_probe\":\"timeout") ||
		cb.has("internal.example") || cb.has("192.0.2.1") {
		t.Fatalf("unsafe or incomplete probe results: %v", cb.status)
	}
}

func TestLineHealthRecoversOnlyActiveLine(t *testing.T) {
	client := &reconnectingSwitchVPNClient{}
	l := newReconnectingSwitchTestLibbox(t, "line-runtime-v1:health", client)
	defer l.Stop()
	line := l.anyConnectLine
	original := l.box
	var direct, vpn atomic.Int32
	l.probeOutboundAddressFunc = func(ctx context.Context, out adapter.Outbound, ep outboundAddressProbeEndpoint, _ int) (string, error) {
		if !ep.destination.Addr.Is4() {
			t.Error("health probe depends on hostname")
		}
		switch out.Tag() {
		case "direct":
			direct.Add(1)
		case "vpn":
			vpn.Add(1)
		default:
			t.Error("unknown line")
		}
		return "192.0.2.1", nil
	}
	first := line.dns
	first.query = func(ctx context.Context, _ netip.Addr, _ []byte, q *mDNS.Msg) (*mDNS.Msg, error) {
		return nil, errMobileDNSTimeout
	}
	for range 8 {
		_, _ = line.Exchange(t.Context(), new(mDNS.Msg).SetQuestion("internal.example.", mDNS.TypeHTTPS))
	}
	if got := line.healthSnapshot(); got.Minute.Queries != 0 || got.State != "" {
		t.Fatalf("auxiliary triggered health: %+v", got)
	}
	for range 10 {
		_, _ = line.Exchange(t.Context(), new(mDNS.Msg).SetQuestion("internal.example.", mDNS.TypeA))
	}
	deadline := time.Now().Add(7 * time.Second)
	for time.Now().Before(deadline) && line.healthSnapshot().Result == "" {
		time.Sleep(10 * time.Millisecond)
	}
	got := line.healthSnapshot()
	if n, _, _ := client.snapshot(); n != 2 || got.Reason != "dns-timeout" || got.Result != "failed" || got.State != "unavailable" || direct.Load() != 3 || vpn.Load() != 3 {
		t.Fatalf("connects=%d direct=%d vpn=%d health=%+v", n, direct.Load(), vpn.Load(), got)
	}
	if l.box != original || l.anyConnectLine != line || !l.IsRunning() {
		t.Fatal("restarted unrelated data plane")
	}
	if !strings.Contains(l.TrafficTotals(), `"health":"unavailable"`) {
		t.Fatal(l.TrafficTotals())
	}
	details := l.Diagnostics()
	var diag diagnostics
	if err := json.Unmarshal([]byte(details), &diag); err != nil || diag.LineHealth == nil || diag.LineHealth.Minute.Timeouts != 10 || strings.Contains(details, "internal.example") || strings.Contains(details, "10.0.0.53") {
		t.Fatalf("unsafe or incomplete diagnostics: %s", details)
	}
	line.mu.RLock()
	r, ctx := line.dns, line.health.ctx
	retryDelay := line.health.dnsRetryDelay
	line.mu.RUnlock()
	if retryDelay != 2*time.Minute {
		t.Fatalf("DNS still failed after a fresh handshake, backoff=%s", retryDelay)
	}
	if l.beginHealthRecovery(ctx, line, r, 0, "dns-timeout", time.Now()) != nil {
		t.Fatal("cooldown ignored")
	}
	line.observeDNS(first, time.Second, nil)
	if line.healthSnapshot().Minute.Queries != 10 {
		t.Fatal("old bridge affected health")
	}
	line.observeDNS(r, time.Second, nil)
	line.observeDNS(r, time.Second, nil)
	if line.healthSnapshot().State != "" {
		t.Fatal("still degraded")
	}
}

func TestLineHealthNetworkReplacement(t *testing.T) {
	client := &reconnectingSwitchVPNClient{}
	l := newReconnectingSwitchTestLibbox(t, "line-runtime-v1:change", client)
	defer l.Stop()
	line := l.anyConnectLine
	r, ctx := line.dns, line.health.ctx
	line.observeDNS(r, time.Second, errMobileDNSTimeout)
	line.mu.Lock()
	line.health.noteDNSRepairFailure(time.Now())
	line.mu.Unlock()
	l.SetDefaultInterface("test0", 1)
	if ctx.Err() != nil || line.dns != r {
		t.Fatal("identical interface restarted check")
	}
	l.SetDefaultInterface("test1", 2)
	if ctx.Err() == nil || line.dns == r || line.healthSnapshot().Minute.Queries != 0 {
		t.Fatal("carried old network evidence")
	}
	line.mu.RLock()
	stillDeferred := !line.health.dnsRetryAfter.IsZero()
	line.mu.RUnlock()
	if stillDeferred {
		t.Fatal("carried a DNS-only cooldown onto the new network")
	}
	if l.beginHealthRecovery(ctx, line, r, 0, "network-change", time.Now()) != nil {
		t.Fatal("stale recovery")
	}
	l.SetDefaultInterface("", -1)
	if got := line.healthSnapshot().State; got != "waiting" {
		t.Fatalf("missing underlay: %s", got)
	}
	if n, _, _ := client.snapshot(); n != 1 {
		t.Fatal("network churn forced login")
	}
}

func TestLineHealthGuardsSwitchSleepAndLateProof(t *testing.T) {
	client := &gatedRecoveryVPNClient{}
	l, cb := startGatedAnyConnect(t, client)
	line := l.anyConnectLine
	r, ctx := line.dns, line.health.ctx
	reject := func(why string) {
		t.Helper()
		if l.beginHealthRecovery(ctx, line, r, 0, "dns-timeout", time.Now()) != nil {
			t.Fatalf("unexpected login: %s", why)
		}
	}
	l.mu.Lock()
	l.switchPreparing = true
	l.mu.Unlock()
	reject("switch preparation")
	l.mu.Lock()
	l.switchPreparing = false
	l.mu.Unlock()
	setGate(t, l, true, true, 60000)
	reject("sleep")
	for range 3 {
		line.observeDNS(r, time.Second, errMobileDNSTimeout)
	}
	eventually(t, "waiting for wake", func() bool { return cb.has(`"health":"waiting"`) })
	setGate(t, l, false, true, 60000)
	reject("failure observed before sleep")
	if client.count() != 1 {
		t.Fatal("health checks spent login budget")
	}
}

func TestLineHealthResumesCheckWhenGateReopens(t *testing.T) {
	client := &gatedRecoveryVPNClient{}
	l, cb := startGatedAnyConnect(t, client)
	line := l.anyConnectLine
	l.probeOutboundAddressFunc = func(context.Context, adapter.Outbound, outboundAddressProbeEndpoint, int) (string, error) {
		return "192.0.2.1", nil
	}
	r := line.dns
	r.query = func(_ context.Context, _ netip.Addr, _ []byte, q *mDNS.Msg) (*mDNS.Msg, error) {
		return new(mDNS.Msg).SetReply(q), nil
	}
	setGate(t, l, true, true, 60000)
	for range 3 {
		line.observeDNS(r, time.Second, errMobileDNSTimeout)
	}
	eventually(t, "waiting for wake", func() bool { return cb.has(`"health":"waiting"`) })
	setGate(t, l, false, true, 60000)
	eventually(t, "check resumed after wake", func() bool { return cb.has(`"health":"ok"`) })
	if client.count() != 1 || line.healthSnapshot().State != "" {
		t.Fatal("resumed check reconnected or left the line degraded")
	}
}

func TestLineHealthHealthyRecheckAvoidsLogin(t *testing.T) {
	client := &gatedRecoveryVPNClient{}
	l, cb := startGatedAnyConnect(t, client)
	line := l.anyConnectLine
	l.probeOutboundAddressFunc = func(context.Context, adapter.Outbound, outboundAddressProbeEndpoint, int) (string, error) {
		return "192.0.2.1", nil
	}
	r := line.dns
	r.query = func(_ context.Context, _ netip.Addr, _ []byte, q *mDNS.Msg) (*mDNS.Msg, error) {
		return new(mDNS.Msg).SetReply(q), nil
	}
	for range 3 {
		line.observeDNS(r, time.Second, errMobileDNSTimeout)
	}
	eventually(t, "health proof", func() bool { return cb.has(`"health":"ok"`) })
	if client.count() != 1 || line.healthSnapshot().State != "" {
		t.Fatal("healthy line reconnected or marked unavailable")
	}
	if line.healthSnapshot().Minute.Queries != 3 {
		t.Fatal("active proof counted as traffic")
	}
}
