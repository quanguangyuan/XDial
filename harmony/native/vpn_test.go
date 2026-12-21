//go:build harmony && arm64

package main

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/libbox"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"golang.org/x/sys/unix"
)

func TestSystemDNS(t *testing.T) {
	got := systemDNS([]string{"*", " 10.0.0.53 ", "", "fe80::1%wlan0", "dns.example", "2001:db8::53"})
	want := []string{"10.0.0.53", "fe80::1%wlan0", "2001:db8::53"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("systemDNS = %q, want %q", got, want)
	}
	if got := systemDNS([]string{"*"}); len(got) != 0 {
		t.Fatalf("placeholder-only list = %q, want empty", got)
	}
}

func TestTunnelConfig(t *testing.T) {
	// Fixture only: the host must copy whatever the compiler emits.
	const source = `{"inbounds":[{"type":"tun","mtu":9000,"address":["10.9.0.1/24","fd12:0::1/64"],"stack":"gvisor"},{"type":"socks","listen_port":1234}]}`
	device, err := tunnelConfig(source)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(device)
	if string(got) != `{"mtu":9000,"addresses":["10.9.0.1/24","fd12::1/64"],"routes":["0.0.0.0/0","::/0"],"dns":["10.9.0.2"]}` {
		t.Fatalf("system TUN %s", got)
	}
	for _, invalid := range []string{
		`{}`, `{"inbounds":[{"type":"socks"}]}`,
		`{"inbounds":[{"type":"tun","mtu":9000,"address":["10.9.0.1/24"]},{"type":"tun","mtu":9000,"address":["10.9.0.1/24"]}]}`,
		`{"inbounds":[{"type":"tun","address":["10.9.0.1/24"]}]}`,
		`{"inbounds":[{"type":"tun","mtu":9000}]}`,
		`{"inbounds":[{"type":"tun","mtu":9000,"address":["10.9.0.1"]}]}`,
		`{"inbounds":[{"type":"tun","mtu":9000,"address":["fd12::1/64"]}]}`,
	} {
		if _, err := tunnelConfig(invalid); err == nil {
			t.Fatalf("accepted %s", invalid)
		}
	}
}

// register installs a fresh core under a test handle and clears it afterwards.
func register(t *testing.T, id uint32) {
	core := libbox.New(nil)
	registry.Lock()
	registry.cores[id] = core
	registry.Unlock()
	t.Cleanup(func() {
		registry.Lock()
		delete(registry.cores, id)
		delete(pending, id)
		delete(inflight, id)
		registry.Unlock()
		core.Stop()
	})
}

// residue reports what a handle still holds in the registry.
func residue(id uint32) (live, prepared, claimed bool) {
	registry.Lock()
	defer registry.Unlock()
	_, live = registry.cores[id]
	_, prepared = pending[id]
	return live, prepared, inflight[id] != nil
}

// releaseWhileHeld releases id from another goroutine while a call is held at
// g, and checks that release waits for that call instead of returning early.
func releaseWhileHeld(t *testing.T, id uint32, g gate) {
	t.Helper()
	<-g.entered
	released := make(chan error, 1)
	go func() { released <- releaseHandle(id) }()
	// The handle disappears at once; the call is still held at the gate.
	for deadline := time.Now().Add(time.Second); ; time.Sleep(time.Millisecond) {
		if live, _, _ := residue(id); !live {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("release did not remove the handle")
		}
	}
	select {
	case err := <-released:
		t.Fatalf("release returned (%v) while the call still held the core", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(g.resume)
	if err := <-released; err != nil {
		t.Fatalf("release: %v", err)
	}
}

// gate blocks a step until the test has acted while the call is in progress.
type gate struct{ entered, resume chan struct{} }

func newGate() gate { return gate{make(chan struct{}), make(chan struct{})} }

func (g gate) hold() {
	close(g.entered)
	<-g.resume
}

func TestOneCallPerHandle(t *testing.T) {
	const id = 1<<31 + 1
	register(t, id)
	g := newGate()
	done := make(chan error, 1)
	go func() {
		_, err := prepareHandle(id, "{}", func(*libbox.Libbox, preparation) (session, tunnel, error) {
			g.hold()
			return session{}, tunnel{}, errors.New("step failed")
		})
		done <- err
	}()
	<-g.entered
	if _, err := prepareHandle(id, "{}", prepare); err == nil || err.Error() != "VPN handle busy" {
		t.Fatalf("concurrent prepare = %v, want busy", err)
	}
	close(g.resume)
	if err := <-done; err == nil || err.Error() != "step failed" {
		t.Fatalf("prepare = %v, want step error", err)
	}
	if live, prepared, claimed := residue(id); !live || prepared || claimed {
		t.Fatal("failed prepare must leave the handle free and unprepared")
	}
}

func TestReleaseDuringPrepare(t *testing.T) {
	const id = 1<<31 + 2
	register(t, id)
	g := newGate()
	done := make(chan error, 1)
	go func() {
		_, err := prepareHandle(id, "{}", func(*libbox.Libbox, preparation) (session, tunnel, error) {
			g.hold()
			return session{}, tunnel{MTU: 1}, nil
		})
		done <- err
	}()
	releaseWhileHeld(t, id, g)
	if err := <-done; err == nil || err.Error() != "VPN handle released" {
		t.Fatalf("prepare = %v, want released", err)
	}
	if live, prepared, claimed := residue(id); live || prepared || claimed {
		t.Fatal("released handle kept a core or session")
	}
}

func TestReleaseDuringStart(t *testing.T) {
	const id = 1<<31 + 3
	register(t, id)
	registry.Lock()
	pending[id] = session{}
	registry.Unlock()
	g := newGate()
	done := make(chan error, 1)
	opened := false
	go func() {
		done <- startHandle(id, 1, func(_ *libbox.Libbox, _ session, _ int, live func() bool) error {
			g.hold()
			// Where startSession would open the TUN: the handle is gone.
			opened = live()
			return nil
		})
	}()
	releaseWhileHeld(t, id, g)
	if err := <-done; err == nil || err.Error() != "VPN handle released" {
		t.Fatalf("start = %v, want released", err)
	}
	if opened {
		t.Fatal("start saw a released handle as alive")
	}
	if live, prepared, claimed := residue(id); live || prepared || claimed {
		t.Fatal("released handle kept a core or session")
	}
	if err := startHandle(id, 1, startSession); err == nil {
		t.Fatal("started a released handle")
	}
}

func TestFailedStartConsumesSession(t *testing.T) {
	const id = 1<<31 + 4
	register(t, id)
	registry.Lock()
	pending[id] = session{}
	registry.Unlock()
	err := startHandle(id, 1, func(*libbox.Libbox, session, int, func() bool) error { return errors.New("step failed") })
	if err == nil || err.Error() != "VPN session start failed" {
		t.Fatalf("start = %v, want start failure", err)
	}
	if live, prepared, claimed := residue(id); !live || prepared || claimed {
		t.Fatal("failed start must consume the session and free the handle")
	}
}

func TestSystemTunnelDoesNotConsumeBorrowedFD(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	live := func() bool { return true }
	for _, fd := range []int{-1, int(r.Fd())} {
		options := tun.Options{MTU: 1500}
		dev, err := systemTunnel(fd, live)(&options, option.TunPlatformOptions{})
		if err == nil || dev != nil {
			t.Fatal("unexpected TUN")
		}
		if options.FileDescriptor != 0 {
			if _, err = unix.FcntlInt(uintptr(options.FileDescriptor), unix.F_GETFD, 0); !errors.Is(err, syscall.EBADF) {
				t.Fatal("duplicate leaked")
			}
		}
	}
	if _, err = r.Stat(); err != nil {
		t.Fatal(err)
	}
	// After release the opener must not touch the fd number at all.
	options := tun.Options{MTU: 1500}
	dev, err := systemTunnel(int(r.Fd()), func() bool { return false })(&options, option.TunPlatformOptions{})
	if err == nil || err.Error() != "VPN handle released" || dev != nil || options.FileDescriptor != 0 {
		t.Fatalf("released opener = %v, fd %d", err, options.FileDescriptor)
	}
}

const dualProfile = `{
 "lines":[{"id":"direct","type":"direct","enabled":true},
 {"id":"ss","type":"shadowsocks","enabled":true,"ss_server":"192.0.2.7","ss_port":18085,"ss_password":"fixture","ss_method":"aes-128-gcm"}],
 "rule_sets":[{"id":"host","type":"manual","enabled":true,"domains":["example.net"]},{"id":"ip","type":"manual","enabled":true,"cidrs":["192.0.2.6/32"]}],
 "scenarios":[{"id":"split","default_line_id":"direct","bindings":[{"rule_set_id":"host","line_id":"ss"},{"rule_set_id":"ip","line_id":"ss"}]},
 {"id":"plain","default_line_id":"direct"}],"active_scenario_id":"split"}`

func TestAcceptanceProfile(t *testing.T) {
	for _, raw := range []string{dualProfile, `{"lines":[{"id":"direct","type":"direct","enabled":true}],"scenarios":[{"id":"d","default_line_id":"direct"}],"active_scenario_id":"d"}`} {
		if err := validateAcceptanceProfile(raw); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range [][2]string{{"fixture", ""}, {"18085", "65536"}, {"shadowsocks", "vmess"}, {"manual", "url"}, {`"line_id":"ss"`, `"line_id":"missing"`}, {`"active_scenario_id":"split"`, `"active_scenario_id":"missing"`}} {
		err := validateAcceptanceProfile(strings.Replace(dualProfile, bad[0], bad[1], 1))
		if err == nil || strings.Contains(err.Error(), "fixture") {
			t.Fatalf("bad validation for %q", bad[0])
		}
	}
}

func TestDualEgressCompilation(t *testing.T) {
	for _, active := range []string{"split", "plain"} {
		raw := strings.Replace(dualProfile, `"active_scenario_id":"split"`, `"active_scenario_id":"`+active+`"`, 1)
		core := libbox.New(nil)
		defer core.Stop()
		data, err := core.PrepareAndroidConfig(raw, `["192.0.2.53"]`, t.TempDir(), nil)
		if err != nil {
			t.Fatal(err)
		}
		device, err := tunnelConfig(data)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Inbounds []struct {
				Type    string
				MTU     int
				Address []string
			}
			Route struct {
				Final string
				Rules []struct {
					Outbound string
					Domain   []string `json:"domain_suffix"`
					CIDR     []string `json:"ip_cidr"`
				}
			}
			DNS struct {
				Final   string
				Servers []struct {
					Type, Tag, Detour, Server, Fallback string
					Captured                            bool `json:"use_captured_dns"`
				}
				Rules []struct {
					Server string
					Domain []string `json:"domain_suffix"`
				}
			}
		}
		if err = json.Unmarshal([]byte(data), &doc); err != nil {
			t.Fatal(err)
		}
		// The host creates the system TUN exactly as compiled.
		for _, in := range doc.Inbounds {
			if in.Type == "tun" && (in.MTU != device.MTU || strings.Join(in.Address, ",") != strings.Join(device.Addresses, ",")) {
				t.Fatalf("system TUN %+v, compiled %+v", device, in)
			}
		}
		direct, proxy, rule, domain, ip := false, false, false, false, false
		// Direct names use the underlay transport, which forwards to the protected
		// UDP server captured from the system network.
		system := map[string]bool{}
		for _, s := range doc.DNS.Servers {
			system[s.Tag] = s.Type == "udp" && s.Server == "192.0.2.53"
		}
		for _, s := range doc.DNS.Servers {
			if s.Tag == doc.DNS.Final && s.Type == "xdial-underlay" && s.Captured && system[s.Fallback] {
				direct = true
			}
			if s.Type == "https" && s.Detour == "proxy-ss" {
				proxy = true
				for _, r := range doc.DNS.Rules {
					if r.Server == s.Tag && len(r.Domain) == 1 && r.Domain[0] == "example.net" {
						rule = true
					}
				}
			}
		}
		for _, r := range doc.Route.Rules {
			if r.Outbound != "proxy-ss" {
				continue
			}
			domain = domain || len(r.Domain) == 1 && r.Domain[0] == "example.net"
			ip = ip || len(r.CIDR) == 1 && r.CIDR[0] == "192.0.2.6/32"
		}
		split := active == "split"
		if doc.Route.Final != "direct" || !direct || proxy != split || rule != split || domain != split || ip != split {
			t.Fatalf("%s final=%q DNS direct=%v proxy=%v bound=%v route domain=%v ip=%v", active, doc.Route.Final, direct, proxy, rule, domain, ip)
		}
	}
}
