//go:build with_gvisor && !windows

package libbox

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/config"
	mDNS "github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/service"
)

const androidSwitchProfile = `{"lines":[{"id":"direct","type":"direct","enabled":true}],"scenarios":[{"id":"one","default_line_id":"direct"},{"id":"two","default_line_id":"direct"}],"active_scenario_id":"one"}`

func startAndroidTestSession(t *testing.T, profile string) (*Libbox, string, *int) {
	t.Helper()
	return startAndroidTestSessionWithInterfaces(t, profile, switchNetworkInterfaces, 1)
}

func startAndroidTestSessionWithInterfaces(t *testing.T, profile, interfaces string, index int) (*Libbox, string, *int) {
	t.Helper()
	l := New(nil)
	l.SetSocketProtector(&testSocketProtector{})
	if err := l.SetNetworkInterfaces(interfaces); err != nil {
		t.Fatal(err)
	}
	l.SetDefaultInterface("test0", index)
	dev := newFakeGVisorTun(1500)
	opens := 0
	l.SetTunOpener(func(*tun.Options, option.TunPlatformOptions) (tun.Tun, error) { opens++; return dev, nil })
	if err := l.SetStablePacketIngress(true); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	config, err := l.PrepareAndroidConfig(profile, `["192.0.2.53"]`, base, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = l.StartAndroidSession(profile, config, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Stop() })
	return l, base, &opens
}

const androidProxyProfile = `{"lines":[{"id":"edge","type":"shadowsocks","enabled":true,"ss_server":"192.0.2.10","ss_port":443,"ss_method":"none","ss_password":"fixture"}],"scenarios":[{"id":"s","default_line_id":"edge"}],"active_scenario_id":"s"}`

func TestAndroidReadinessRequiresCurrentProxyProof(t *testing.T) {
	l, base, _ := startAndroidTestSession(t, androidProxyProfile)
	calls := 0
	l.probeOutboundTLSCapabilitiesFunc = func(ctx context.Context, out adapter.Outbound) outboundTLSCapabilities {
		calls++
		if out.Tag() != "proxy-edge" {
			t.Fatalf("wrong outbound %s", out.Tag())
		}
		if calls == 1 || calls == 3 {
			return outboundTLSCapabilities{IPv4: outboundTLSFamilyCapability{FailureClass: lineReadinessTransient}}
		}
		return successfulNetworkProof(ctx, out)
	}
	if ready, err := l.AndroidSessionReady(androidProxyProfile, 1000); ready || err != nil {
		t.Fatalf("unreachable proxy: %v %v", ready, err)
	}
	if ready, err := l.AndroidSessionReady(androidProxyProfile, 1000); !ready || err != nil {
		t.Fatalf("retry: %v %v", ready, err)
	}
	source := l.box
	if err := l.PrepareAndroidSwitch(androidProxyProfile, `["192.0.2.53"]`, base, switchNetworkInterfaces, "test0", 1, nil); err != nil {
		t.Fatal(err)
	}
	if ready, err := l.AndroidPreparedSwitchReady(androidProxyProfile, 1000); ready || err != nil || calls != 3 {
		t.Fatalf("candidate borrowed old proof: %v %v calls=%d", ready, err, calls)
	}
	if err := l.CommitPreparedSwitch(); err == nil || l.box != source {
		t.Fatal("unproven candidate replaced source")
	}
	if err := l.AbortPreparedSwitch(); err != nil {
		t.Fatal(err)
	}
	if ready, err := l.AndroidSessionReady(androidProxyProfile, 1000); !ready || err != nil {
		t.Fatalf("source lost after abort: %v %v", ready, err)
	}
	l.mu.Lock()
	l.networkEpoch = "superseded"
	l.mu.Unlock()
	if ready, err := l.AndroidSessionReady(androidProxyProfile, 1000); ready || readinessErrorCode(err) != lineReadinessSuperseded {
		t.Fatalf("stale proof: %v %v", ready, err)
	}
}

func TestAndroidRecoveryRequiresNewSubscriptionProof(t *testing.T) {
	profile := transparentProxySubscriptionCapabilityProfile()
	data, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	want := config.BuildSubscriptionRuntimeCatalog(&profile, config.PlatformNE).Subscriptions[0].ReadinessTags
	for _, recovering := range []bool{false, true} {
		l, _, _ := startAndroidTestSession(t, string(data))
		var got []string
		l.probeOutboundTLSCapabilitiesFunc = func(ctx context.Context, out adapter.Outbound) outboundTLSCapabilities {
			got = append(got, out.Tag())
			if recovering {
				return outboundTLSCapabilities{IPv4: outboundTLSFamilyCapability{FailureClass: lineReadinessTerminal}}
			}
			return successfulNetworkProof(ctx, out)
		}
		ready, err := l.AndroidSessionReady(string(data), 1000)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("subscription probes %v, want %v", got, want)
		}
		if recovering {
			if ready || err == nil {
				t.Fatalf("recovered on stale proof: %v %v", ready, err)
			}
		} else if !ready || err != nil {
			t.Fatalf("initial proof: %v %v", ready, err)
		}
		if err := l.Stop(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAndroidSwitchKeepsIngressAndDetachedCandidate(t *testing.T) {
	l, base, opens := startAndroidTestSession(t, androidSwitchProfile)
	l.probeOutboundTLSCapabilitiesFunc = func(context.Context, adapter.Outbound) outboundTLSCapabilities {
		t.Fatal("Direct must not require TLS")
		return outboundTLSCapabilities{}
	}
	if ready, err := l.AndroidSessionReady(androidSwitchProfile, 1000); !ready || err != nil {
		t.Fatalf("direct: %v %v", ready, err)
	}
	var err error
	source := l.box
	ingress := l.packetIngress
	// A failed VPN lookup must leave the committed Direct session intact.
	var lookupHost string
	err = l.PrepareAndroidSwitch(androidVPNLookupProfile, `["fe80::5%1","192.0.2.53"]`, base, switchNetworkInterfaces, "test0", 1,
		androidLookupFunc(func(host string, answer *AndroidServerAnswer) AndroidLookupCancel {
			lookupHost = host
			answer.Failure(false)
			return nil
		}))
	if err == nil || lookupHost != "gateway.example.invalid" || l.box != source || l.packetIngress != ingress || l.preparedSwitch != nil {
		t.Fatalf("failed candidate lookup: host=%q err=%v", lookupHost, err)
	}
	c, err := NewScenarioController(androidSwitchProfile, "{}", false)
	if err != nil {
		t.Fatal(err)
	}
	c.SelectScenario("two")
	target, err := c.ProfileForProposal(1)
	if err != nil {
		t.Fatal(err)
	}
	if err = l.PrepareAndroidSwitch(target, `["192.0.2.53"]`, base, switchNetworkInterfaces, "test0", 1, nil); err != nil {
		t.Fatal(err)
	}
	// The wrapper releases/cancels its preparation lease on return. It must not
	// cancel the independently owned candidate or its future flows.
	if l.preparedSwitch.runtimeCtx.Err() != nil {
		t.Fatal("candidate tied to preparation lifetime")
	}
	if l.box != source || *opens != 1 {
		t.Fatal("preparation replaced source or TUN")
	}
	if ready, err := l.AndroidPreparedSwitchReady(target, 1000); err != nil || !ready {
		t.Fatalf("%v %v", ready, err)
	}
	if err = l.CommitPreparedSwitch(); err != nil {
		t.Fatal(err)
	}
	if err = l.RetireCommittedSwitch(); err != nil {
		t.Fatal(err)
	}
	if l.packetIngress != ingress || *opens != 1 || l.runtimeCtx.Err() != nil || l.packetIngress.generation().ctx.Err() != nil {
		t.Fatal("source retirement killed candidate/ingress")
	}
	if err = l.PrepareAndroidSwitch(target, `["192.0.2.53"]`, base, switchNetworkInterfaces, "test0", 1, nil); err != nil {
		t.Fatal(err)
	}
	l.CancelPreparation()
	if err = l.CommitPreparedSwitch(); err == nil {
		t.Fatal("cancelled candidate committed")
	}
	if err = l.AbortPreparedSwitch(); err != nil {
		t.Fatal(err)
	}
	if l.runtimeCtx.Err() != nil {
		t.Fatal("cancel killed committed runtime")
	}
}

// The system owns the TUN, so a candidate cannot change its MTU in place.
func TestAndroidSwitchRejectsDifferentTUNOptions(t *testing.T) {
	l := New(nil)
	defer l.Stop()
	l.SetSocketProtector(&testSocketProtector{})
	if err := l.SetNetworkInterfaces(switchNetworkInterfaces); err != nil {
		t.Fatal(err)
	}
	l.SetDefaultInterface("test0", 1)
	dev := newFakeGVisorTun(1500)
	l.SetTunOpener(func(*tun.Options, option.TunPlatformOptions) (tun.Tun, error) { return dev, nil })
	if err := l.SetStablePacketIngress(true); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	compiled, err := l.PrepareAndroidConfig(androidSwitchProfile, `["192.0.2.53"]`, base, nil)
	if err != nil {
		t.Fatal(err)
	}
	changed := regexp.MustCompile(`"mtu":\s*4064`).ReplaceAllString(compiled, `"mtu":1500`)
	if changed == compiled {
		t.Fatal("compiled Android MTU is no longer 4064")
	}
	if err = l.StartAndroidSession(androidSwitchProfile, changed, nil); err != nil {
		t.Fatal(err)
	}
	source := l.box
	target := strings.Replace(androidSwitchProfile, `"active_scenario_id":"one"`, `"active_scenario_id":"two"`, 1)
	if err = l.PrepareAndroidSwitch(target, `["192.0.2.53"]`, base, switchNetworkInterfaces, "test0", 1, nil); err == nil {
		t.Fatal("accepted a candidate with a different TUN MTU")
	}
	if l.box != source || !l.running {
		t.Fatal("rejected candidate disturbed the source")
	}
}

func TestPacketSwitchParentCancellationOnlyDuringPreparation(t *testing.T) {
	l, _, _ := startPacketTestRuntime(t)
	parent, cancel := context.WithCancel(context.Background())
	if err := l.prepareSwitchContext(parent, packetTestConfig("192.0.2.2", false), "", "", nil, "", "", switchNetworkInterfaces, "test0", 1); err != nil {
		t.Fatal(err)
	}
	cancel()
	if l.preparedSwitch.runtimeCtx.Err() != nil {
		t.Fatal("published candidate retained preparation parent")
	}
	l.AbortPreparedSwitch()
	parent, cancel = context.WithCancel(context.Background())
	cancel()
	if err := l.prepareSwitchContext(parent, packetTestConfig("192.0.2.3", false), "", "", nil, "", "", switchNetworkInterfaces, "test0", 1); err == nil {
		t.Fatal("cancelled parent published candidate")
	}
	if l.preparedSwitch != nil || l.runtimeCtx.Err() != nil {
		t.Fatal("failed preparation damaged source")
	}
}

func TestPacketGenerationCloseWaitsForAllBorrowers(t *testing.T) {
	g := newPacketGeneration(context.Background(), nil)
	if !g.enter() {
		t.Fatal("cannot enter")
	}
	first, second := make(chan struct{}), make(chan struct{})
	go func() { g.close(); close(first) }()
	<-g.ctx.Done()
	go func() { g.close(); close(second) }()
	select {
	case <-second:
		t.Fatal("second close bypassed outstanding borrower")
	case <-time.After(20 * time.Millisecond):
	}
	g.calls.Done()
	for _, done := range []chan struct{}{first, second} {
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("close stuck")
		}
	}
	if !errors.Is(g.ctx.Err(), context.Canceled) {
		t.Fatal("context not cancelled")
	}
}

func TestAndroidSwitchReconnectOnlyForExclusiveIdentityChanges(t *testing.T) {
	vpn := `{"lines":[{"id":"vpn","type":"vpn","enabled":true,"vpn_server":"https://switch.invalid","vpn_username":"fixture","vpn_password":"fixture"}],"scenarios":[{"id":"s","default_line_id":"vpn"}],"active_scenario_id":"s"}`
	p, err := config.ParseRuntimeProfile([]byte(vpn))
	if err != nil {
		t.Fatal(err)
	}
	identity, err := lineRuntimeIdentity(p, p.ActiveVPNLine())
	if err != nil {
		t.Fatal(err)
	}
	l := New(nil)
	l.running = true
	l.packetIngress = &packetIngress{}
	l.activeAnyConnectCapability = &anyConnectRuntimeCapability{}
	l.anyConnectRuntimeIdentity = identity
	if reconnect, err := l.AndroidSwitchRequiresReconnect(vpn); err != nil || reconnect {
		t.Fatalf("same identity %v %v", reconnect, err)
	}
	changed := strings.Replace(vpn, "switch.invalid", "changed.invalid", 1)
	if reconnect, err := l.AndroidSwitchRequiresReconnect(changed); err != nil || !reconnect {
		t.Fatalf("changed identity %v %v", reconnect, err)
	}
	if reconnect, err := l.AndroidSwitchRequiresReconnect(androidSwitchProfile); err != nil || reconnect {
		t.Fatalf("Direct must drain old VPN %v %v", reconnect, err)
	}
	l.running = false
	if _, err = l.AndroidSwitchRequiresReconnect(vpn); err == nil {
		t.Fatal("stopped runtime classified as usable")
	}
}

func TestAndroidDirectIPv4OnlySessionDNS(t *testing.T) {
	// Darwin refreshes addresses by index. Avoid aliasing a real host interface.
	const wifi = `[{"name":"test0","index":999999,"type":"wifi","facts":{"mtu":1500,"flags":17,"addresses":["192.0.2.10/24","fe80::7/64"]}}]`
	l, _, _ := startAndroidTestSessionWithInterfaces(t, androidSwitchProfile, wifi, 999999)
	router := service.FromContext[adapter.DNSRouter](l.runtimeCtx)
	ctx, cancel := context.WithTimeout(l.runtimeCtx, time.Second)
	defer cancel()
	query := new(mDNS.Msg).SetQuestion("site.example.", mDNS.TypeAAAA)
	response, err := router.Exchange(ctx, query, adapter.DNSQueryOptions{})
	if err != nil || response == nil || response.Rcode != mDNS.RcodeSuccess || len(response.Answer) != 0 || l.runtimeDiag.underlayDNSSuppressedAAAA.Load() != 1 {
		t.Fatalf("expected local NODATA for IPv4-only Wi-Fi, got %v err=%v", response, err)
	}
}
