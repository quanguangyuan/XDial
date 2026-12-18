//go:build !windows

package libbox

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/engine"
	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
	"sslcon/session"
)

type reconnectingSwitchVPNClient struct {
	mu              sync.Mutex
	session         *session.ConnSession
	connects        int
	disconnects     int
	lastDialAddress string
	blockSecond     bool
	secondStarted   chan struct{}
	releaseSecond   chan struct{}
}

func (c *reconnectingSwitchVPNClient) Connect(cfg engine.VPNConfig) (*engine.VPNInfo, error) {
	c.mu.Lock()
	c.connects++
	attempt := c.connects
	c.lastDialAddress = cfg.DialAddress
	block := c.blockSecond && attempt == 2
	started := c.secondStarted
	release := c.releaseSecond
	c.mu.Unlock()

	if block {
		if started != nil {
			close(started)
		}
		if release != nil {
			<-release
		}
	}

	sess := newStartTestSession()
	c.mu.Lock()
	c.session = sess
	c.mu.Unlock()
	return &engine.VPNInfo{
		VPNAddress: "10.0.0.2",
		DNS:        []string{"10.0.0.53"},
		MTU:        1400,
	}, nil
}

func (c *reconnectingSwitchVPNClient) Session() *session.ConnSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.session
}

func (c *reconnectingSwitchVPNClient) Disconnect() {
	c.mu.Lock()
	c.disconnects++
	sess := c.session
	c.mu.Unlock()
	if sess != nil {
		select {
		case <-sess.CloseChan:
		default:
			close(sess.CloseChan)
		}
	}
}

func (c *reconnectingSwitchVPNClient) snapshot() (connects int, dialAddress string, sess *session.ConnSession) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.connects, c.lastDialAddress, c.session
}

func newReconnectingSwitchTestLibbox(
	t *testing.T,
	identity string,
	client *reconnectingSwitchVPNClient,
) *Libbox {
	t.Helper()
	instance := New(nil)
	instance.vpn = client
	instance.anyConnectRetryDelays = []time.Duration{0, 0, 0}
	if err := instance.SetNetworkInterfaces(switchNetworkInterfaces); err != nil {
		t.Fatalf("set network interfaces: %v", err)
	}
	instance.SetDefaultInterface("test0", 1)
	if err := instance.StartResolvedWithLineRuntimes(
		"vpn.example.com",
		"198.51.100.10",
		"alice",
		"secret",
		false,
		identity,
		"",
		"",
		switchAnyConnectConfig,
	); err != nil {
		t.Fatalf("start AnyConnect test Libbox: %v", err)
	}
	return instance
}

func TestProbePreparedSwitchAnyConnectWaitsForInFlightRecovery(t *testing.T) {
	const identity = "line-runtime-v1:inflight-recovery"
	var releaseOnce sync.Once
	client := &reconnectingSwitchVPNClient{
		blockSecond:   true,
		secondStarted: make(chan struct{}),
		releaseSecond: make(chan struct{}),
	}
	releaseSecond := func() {
		releaseOnce.Do(func() { close(client.releaseSecond) })
	}
	t.Cleanup(releaseSecond)
	instance := newReconnectingSwitchTestLibbox(t, identity, client)
	defer instance.Stop()

	_, _, firstSess := client.snapshot()
	close(firstSess.CloseChan)

	select {
	case <-client.secondStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight AnyConnect recovery did not start")
	}

	// PrepareSwitch must succeed even while the shared AnyConnect capability is
	// mid-reconnect on iOS/tvOS (no network-epoch readiness generation).
	if err := instance.PrepareSwitchWithAnyConnectAndLineRuntimeIDs(
		"vpn.example.com",
		"198.51.100.20",
		"alice",
		"secret",
		false,
		"company",
		identity,
		"",
		"",
		switchAnyConnectConfig,
		switchNetworkInterfaces,
		"test0",
		1,
	); err != nil {
		t.Fatalf("prepare switch while reconnecting: %v", err)
	}

	var probeCalls atomic.Int32
	instance.probeOutboundAddressFunc = func(
		_ context.Context,
		outbound adapter.Outbound,
		_ outboundAddressProbeEndpoint,
		_ int,
	) (string, error) {
		probeCalls.Add(1)
		vpnOut, ok := outbound.(*vpnOutbound)
		if !ok || !vpnOut.line.available() {
			return "", fmt.Errorf("outbound address probe dial failed: %w", errAnyConnectLineUnavailable)
		}
		return "203.0.113.42", nil
	}

	probeDone := make(chan struct {
		address string
		err     error
	}, 1)
	go func() {
		addr, err := instance.ProbePreparedSwitchOutboundIP("vpn", 5_000)
		probeDone <- struct {
			address string
			err     error
		}{addr, err}
	}()

	time.Sleep(40 * time.Millisecond)
	releaseSecond()

	select {
	case res := <-probeDone:
		if res.err != nil || res.address != "203.0.113.42" {
			t.Fatalf("probe prepared switch = (%q, %v), want (203.0.113.42, nil)", res.address, res.err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("probe did not finish after recovery completed")
	}

	if err := instance.CommitPreparedSwitch(); err != nil {
		t.Fatalf("commit after waited recovery: %v", err)
	}
	if connects, _, _ := client.snapshot(); connects != 2 {
		t.Fatalf("connect count = %d, want 2 (no duplicate redial)", connects)
	}
	if probeCalls.Load() == 0 {
		t.Fatal("expected probe to run after recovery")
	}
}

func TestProbePreparedSwitchAnyConnectRecoversStaleSessionAfterBoundedTimeout(t *testing.T) {
	const identity = "line-runtime-v1:stale-timeout"
	origStale := anyConnectStaleProbeBudget
	origSwitch := anyConnectSwitchProbeBudget
	origStagger := legacyAddressProbeStagger
	anyConnectStaleProbeBudget = 120 * time.Millisecond
	anyConnectSwitchProbeBudget = 180 * time.Millisecond
	legacyAddressProbeStagger = 40 * time.Millisecond
	t.Cleanup(func() {
		anyConnectStaleProbeBudget = origStale
		anyConnectSwitchProbeBudget = origSwitch
		legacyAddressProbeStagger = origStagger
	})

	client := &reconnectingSwitchVPNClient{}
	instance := newReconnectingSwitchTestLibbox(t, identity, client)
	defer instance.Stop()

	if err := instance.PrepareSwitchWithAnyConnectAndLineRuntimeIDs(
		"vpn.example.com",
		"198.51.100.30",
		"alice",
		"secret",
		false,
		"company",
		identity,
		"",
		"",
		switchAnyConnectConfig,
		switchNetworkInterfaces,
		"test0",
		1,
	); err != nil {
		t.Fatalf("prepare switch: %v", err)
	}

	// Simulate a half-open session on the old network: probes against the
	// initial revision hang until their bounded context expires; probes after
	// recovery succeed immediately.
	instance.probeOutboundAddressFunc = func(
		ctx context.Context,
		_ adapter.Outbound,
		_ outboundAddressProbeEndpoint,
		_ int,
	) (string, error) {
		connects, _, _ := client.snapshot()
		if connects == 1 {
			<-ctx.Done()
			return "", fmt.Errorf("AnyConnect outbound: tunnel DNS failed: %w", ctx.Err())
		}
		return "203.0.113.77", nil
	}

	started := time.Now()
	address, err := instance.ProbePreparedSwitchOutboundIP("vpn", 2_000)
	elapsed := time.Since(started)
	if err != nil || address != "203.0.113.77" {
		t.Fatalf("probe prepared switch = (%q, %v), want (203.0.113.77, nil)", address, err)
	}
	if elapsed >= 1500*time.Millisecond {
		t.Fatalf("stale probe recovery took %v, expected bounded first attempt", elapsed)
	}
	connects, dialAddress, _ := client.snapshot()
	if connects != 2 {
		t.Fatalf("connect count = %d, want 2", connects)
	}
	if dialAddress != "198.51.100.30" {
		t.Fatalf("recovery dialAddress = %q, want refreshed 198.51.100.30", dialAddress)
	}
}

func TestProbePreparedSwitchAnyConnectReplacesSessionWhenCarrierInterfaceDisappears(t *testing.T) {
	const identity = "line-runtime-v1:carrier-gone"
	client := &reconnectingSwitchVPNClient{}
	instance := newReconnectingSwitchTestLibbox(t, identity, client)
	defer instance.Stop()

	// Switch to cellular-only Underlay where test0 (index 1) is no longer present.
	const cellularInterfaces = `[{"name":"pdp_ip0","index":2,"type":"cellular"}]`
	if err := instance.PrepareSwitchWithAnyConnectAndLineRuntimeIDs(
		"vpn.example.com",
		"198.51.100.40",
		"alice",
		"secret",
		false,
		"company",
		identity,
		"",
		"",
		switchAnyConnectConfig,
		cellularInterfaces,
		"pdp_ip0",
		2,
	); err != nil {
		t.Fatalf("prepare switch on new carrier: %v", err)
	}

	var firstProbeConnects atomic.Int32
	instance.probeOutboundAddressFunc = func(
		_ context.Context,
		_ adapter.Outbound,
		_ outboundAddressProbeEndpoint,
		_ int,
	) (string, error) {
		connects, _, _ := client.snapshot()
		firstProbeConnects.CompareAndSwap(0, int32(connects))
		return "203.0.113.88", nil
	}

	address, err := instance.ProbePreparedSwitchOutboundIP("vpn", 2_000)
	if err != nil || address != "203.0.113.88" {
		t.Fatalf("probe prepared switch = (%q, %v), want (203.0.113.88, nil)", address, err)
	}
	if firstProbeConnects.Load() != 2 {
		t.Fatalf("first probe observed connect=%d, want 2 (reconnected before probing dead carrier)", firstProbeConnects.Load())
	}
	_, dialAddress, _ := client.snapshot()
	if dialAddress != "198.51.100.40" {
		t.Fatalf("recovery dialAddress = %q, want 198.51.100.40", dialAddress)
	}
}

func TestProbePreparedSwitchAnyConnectDoesNotReconnectOnHTTPFailure(t *testing.T) {
	const identity = "line-runtime-v1:http-error"
	origStagger := legacyAddressProbeStagger
	legacyAddressProbeStagger = 10 * time.Millisecond
	t.Cleanup(func() { legacyAddressProbeStagger = origStagger })

	client := &reconnectingSwitchVPNClient{}
	instance := newReconnectingSwitchTestLibbox(t, identity, client)
	defer instance.Stop()

	if err := prepareSwitchWithLineIDForTest(instance, switchAnyConnectConfig, "company", identity); err != nil {
		t.Fatalf("prepare switch: %v", err)
	}

	instance.probeOutboundAddressFunc = func(
		_ context.Context,
		_ adapter.Outbound,
		_ outboundAddressProbeEndpoint,
		_ int,
	) (string, error) {
		return "", newOutboundAddressProbeError("http-status-503", errors.New("address probe returned HTTP 503"))
	}

	if _, err := instance.ProbePreparedSwitchOutboundIP("vpn", 2_000); err == nil {
		t.Fatal("expected HTTP 503 probe failure")
	}
	if connects, _, _ := client.snapshot(); connects != 1 {
		t.Fatalf("connect count = %d, want 1 (HTTP 503 proved tunnel transport works)", connects)
	}
}

func TestProbePreparedSwitchAnyConnectRecoversWhenFirstProbeHitsReconnecting(t *testing.T) {
	const identity = "line-runtime-v1:probe-triggers-reset"
	origStagger := legacyAddressProbeStagger
	legacyAddressProbeStagger = 10 * time.Millisecond
	t.Cleanup(func() { legacyAddressProbeStagger = origStagger })

	client := &reconnectingSwitchVPNClient{}
	instance := newReconnectingSwitchTestLibbox(t, identity, client)
	defer instance.Stop()

	if err := instance.PrepareSwitchWithAnyConnectAndLineRuntimeIDs(
		"vpn.example.com",
		"198.51.100.50",
		"alice",
		"secret",
		false,
		"company",
		identity,
		"",
		"",
		switchAnyConnectConfig,
		switchNetworkInterfaces,
		"test0",
		1,
	); err != nil {
		t.Fatalf("prepare switch: %v", err)
	}

	_, _, firstSess := client.snapshot()
	var resetOnce sync.Once
	instance.probeOutboundAddressFunc = func(
		_ context.Context,
		_ adapter.Outbound,
		_ outboundAddressProbeEndpoint,
		_ int,
	) (string, error) {
		connects, _, _ := client.snapshot()
		if connects == 1 {
			// Simulate the probe write triggering tls-write-reset and hitting
			// errAnyConnectLineUnavailable while recovery runs.
			resetOnce.Do(func() { close(firstSess.CloseChan) })
			return "", fmt.Errorf("outbound address probe dial failed: %w", errAnyConnectLineUnavailable)
		}
		return "203.0.113.99", nil
	}

	address, err := instance.ProbePreparedSwitchOutboundIP("vpn", 3_000)
	if err != nil || address != "203.0.113.99" {
		t.Fatalf("probe prepared switch = (%q, %v), want (203.0.113.99, nil)", address, err)
	}
	if connects, dialAddress, _ := client.snapshot(); connects != 2 || dialAddress != "198.51.100.50" {
		t.Fatalf("post-recovery snapshot = (connects=%d, dialAddress=%q), want (2, 198.51.100.50)", connects, dialAddress)
	}
	if err := instance.CommitPreparedSwitch(); err != nil {
		t.Fatalf("commit switch after reset recovery: %v", err)
	}
}

type blockingCancelProbeConn struct {
	closed     chan struct{}
	closeOnce  sync.Once
	expired    chan struct{}
	expireOnce sync.Once
}

func (c *blockingCancelProbeConn) Read([]byte) (int, error) {
	<-c.closed
	return 0, net.ErrClosed
}
func (c *blockingCancelProbeConn) Write(p []byte) (int, error) { return len(p), nil }
func (c *blockingCancelProbeConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}
func (c *blockingCancelProbeConn) LocalAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 10000}
}
func (c *blockingCancelProbeConn) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(1, 1, 1, 1), Port: 443}
}
func (c *blockingCancelProbeConn) SetDeadline(time.Time) error {
	c.expireOnce.Do(func() { close(c.expired) })
	return nil
}
func (c *blockingCancelProbeConn) SetReadDeadline(time.Time) error  { return nil }
func (c *blockingCancelProbeConn) SetWriteDeadline(time.Time) error { return nil }

type blockingCancelProbeOutbound struct {
	adapter.Outbound
	conn *blockingCancelProbeConn
}

func (o *blockingCancelProbeOutbound) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return o.conn, nil
}

func TestFetchOutboundProbeClosesConnImmediatelyOnContextCancel(t *testing.T) {
	conn := &blockingCancelProbeConn{closed: make(chan struct{}), expired: make(chan struct{})}
	outbound := &blockingCancelProbeOutbound{conn: conn}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		_, err := fetchOutboundProbe(ctx, outbound, outboundAddressProbeEndpoints[1], 1)
		done <- err
	}()

	time.Sleep(30 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected cancelled probe error")
		}
	case <-time.After(time.Second):
		t.Fatal("fetchOutboundProbe did not unblock after context cancellation")
	}
	select {
	case <-conn.closed:
	default:
		t.Fatal("probe conn was not closed on cancellation")
	}
	// The TLS handshake closes the conn on cancellation by itself, so the probe can
	// return before its own AfterFunc goroutine has expired the deadline.
	select {
	case <-conn.expired:
	case <-time.After(time.Second):
		t.Fatal("probe conn deadline was not cleared/expired on cancellation")
	}
}
