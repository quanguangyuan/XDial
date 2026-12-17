//go:build !windows

package libbox

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/kafeifei/xdial/core/engine"
)

func TestAndroidStartupFailureAcrossHandover(t *testing.T) {
	socket := func(err error) error { return &net.OpError{Op: "dial", Net: "tcp4", Err: err} }
	for _, tc := range []struct {
		name                    string
		err                     error
		shared, stable, changed bool
	}{
		{"aborted", socket(os.NewSyscallError("connect", syscall.ECONNABORTED)), false, true, true},
		{"timeout", context.DeadlineExceeded, true, true, true},
		{"temporary DNS", &net.DNSError{IsTemporary: true}, true, true, true},
		{"unclassified dial", socket(errors.New("transport interrupted")), false, false, true},
		{"unclassified read", &net.OpError{Op: "read", Err: syscall.EIO}, false, false, true},
		{"lost capability", errAnyConnectStartupCapabilityLost, false, false, true},
		{"same message without typed cause", errors.New("AnyConnect capability is unavailable"), false, false, false},
		{"permission plus lost capability", errors.Join(syscall.EPERM, errAnyConnectStartupCapabilityLost), false, false, false},
		{"credentials", errors.New("AnyConnect connect: Login failed"), false, false, false},
		{"invalid configuration", errors.New("invalid profile"), false, false, false},
		{"unknown non-network", errors.New("unknown"), false, false, false},
		{"permission", socket(syscall.EACCES), false, false, false},
		{"operation prohibited", socket(syscall.EPERM), false, false, false},
		{"permission plus timeout", errors.Join(syscall.EACCES, context.DeadlineExceeded), true, false, false},
		{"prohibited plus reset", errors.Join(syscall.EPERM, syscall.ECONNRESET), true, false, false},
		{"cancelled plus abort", errors.Join(context.Canceled, syscall.ECONNABORTED), false, false, false},
		{"certificate plus abort", errors.Join(x509.UnknownAuthorityError{}, syscall.ECONNABORTED), false, false, false},
		{"certificate", socket(x509.UnknownAuthorityError{}), false, false, false},
		{"cancelled", socket(context.Canceled), false, false, false},
		{"invalid endpoint", socket(&net.AddrError{Err: "invalid port"}), false, false, false},
		{"no such host", socket(&net.DNSError{IsNotFound: true}), false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := New(nil)
			l.vpn = &startTestVPNClient{connectErr: tc.err}
			l.SetNetworkInterfaces(switchNetworkInterfaces)
			l.SetDefaultInterface("test0", 1)
			start := l.StartAndroidSessionResult(androidVPNLookupProfile, "{}", androidLookupFunc(func(_ string, answer *AndroidServerAnswer) AndroidLookupCancel {
				answer.Success("192.0.2.1")
				return nil
			}))
			if !strings.Contains(start.Message, "anyconnect dial:") {
				t.Fatalf("did not reach VPN dial: %s", start.Message)
			}
			shared := startupResult("", tc.err)
			if shared.Retryable != tc.shared || shared.retryOnNetworkChange {
				t.Fatalf("shared startup changed: %+v", shared)
			}
			// Inject the same cause through the bound resolver during a cold
			// rule fetch. Both Android entry points must preserve the hint.
			prep := New(nil)
			if err := prep.SetSocketProtector(&testSocketProtector{}); err != nil {
				t.Fatal(err)
			}
			rule := prep.PrepareAndroidConfigResult(vpnScenarioWithRemoteRule(), `["192.0.2.53"]`, t.TempDir(), androidLookupFunc(func(_ string, answer *AndroidServerAnswer) AndroidLookupCancel {
				answer.finish(androidLookupResult{err: tc.err})
				return nil
			}))
			if !strings.Contains(rule.Message, "no valid local copy") {
				t.Fatalf("did not reach rule fetch: %s", rule.Message)
			}
			for stage, r := range map[string]*StartupResult{"start": start, "prepare": rule} {
				if r.Retryable != tc.stable || (r.Retryable || r.retryOnNetworkChange) != tc.changed {
					t.Fatalf("%s stable=%v retry only on change=%v", stage, r.Retryable, r.retryOnNetworkChange)
				}
			}
		})
	}
}

func TestAndroidStartupLostAnyConnectCapability(t *testing.T) {
	// The dial succeeded, but its session disappeared before publication.
	client := &startTestVPNClient{
		session: newStartTestSession(),
		info:    &engine.VPNInfo{VPNAddress: "10.0.0.2", DNS: []string{"10.0.0.53"}, MTU: 1400},
	}
	client.Disconnect()
	l := New(nil)
	l.vpn = client
	l.SetNetworkInterfaces(switchNetworkInterfaces)
	l.SetDefaultInterface("test0", 1)
	result := l.StartAndroidSessionResult(androidVPNLookupProfile, "{}", androidLookupFunc(func(_ string, answer *AndroidServerAnswer) AndroidLookupCancel {
		answer.Success("192.0.2.1")
		return nil
	}))
	if result.Message != "AnyConnect capability is unavailable" || result.Retryable || !result.retryOnNetworkChange {
		t.Fatalf("expected retry only on handover, got %+v", result)
	}
}
