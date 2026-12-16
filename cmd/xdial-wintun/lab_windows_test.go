//go:build windows && with_gvisor

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"github.com/miekg/dns"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"sslcon/base"
	"sslcon/session"
)

// Only the opt-in, disposable Windows runner changes its own adapter table.
// Trust the disposable server in one child process, never in the OS store.
func TestWintunLab(t *testing.T) {
	if os.Getenv("XDIAL_WINTUN_LAB") != "temporary-host" {
		t.Skip("requires a disposable Windows host")
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Fatal("driver test requires an elevated runner")
	}
	if os.Getenv("XDIAL_LAB_CHILD") == "" {
		modes := []string{"system-vpn", "system-browser", "system-scene", "system-once", "system-no-route", "system-no-dns", "system-peer-close", "system-conflict", "local-stop", "peer-close", "timed-stop", "tray-stop", "tray-exit", "rule-hit", "rule-miss", "rule-block", "rule-wide-first", "rule-host-first", "rule-default-block", "rule-invert-vpn", "rule-invert-default", "rule-invert-next", "rule-invert-block", "domain-first", "domain-ip-first", "domain-absent", "domain-miss", "scene-reuse", "tray-peer-close", "traffic", "steady", "outage", "uplink-change", "resume", "transient"}
		modes = append(modes, "shared-ip-aba", "shared-ip-bab")
		modes = append(modes, streamCases...)
		modes = append(modes, "default-http-first", "default-tls-first", "default-http-absent", "default-tls-incomplete", "default-tcp-opaque", "default-domain-miss")
		for _, mode := range append(modes, fallbackCases...) {
			if !t.Run(mode, func(t *testing.T) { runLabChild(t, mode) }) {
				return
			}
		}
		return
	}
	baseline := readDefaults(t)
	t.Cleanup(func() { checkDefaults(t, baseline, "after stop") })
	switch os.Getenv("XDIAL_LAB_CHILD") {
	case "system-browser", "system-vpn", "system-scene", "system-once", "system-no-route", "system-no-dns", "system-peer-close", "system-conflict":
		testSystemVPN(t, baseline)
		return
	}
	base.Cfg.NoDTLS = true
	target := netip.MustParsePrefix("10.253.255.241/32")
	if routeIndex(t, target) != 0 || !routeAvailable(target) {
		t.Fatal("existing test route")
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	var local []netip.Prefix
	for _, a := range addrs {
		if p, e := netip.ParsePrefix(a.String()); e == nil {
			local = append(local, p)
		}
	}
	if err = checkRoute(target, netip.MustParseAddr("127.0.0.1"), local); err != nil {
		t.Fatal(err)
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	var nic net.Interface
	for _, n := range interfaces {
		if n.Flags&net.FlagUp != 0 && n.Flags&net.FlagLoopback == 0 {
			nic = n
			break
		}
	}
	if nic.Index == 0 {
		t.Fatal("no active underlay")
	}
	name := "XDial-" + rand.Text()[:10]
	mode := os.Getenv("XDIAL_LAB_CHILD")
	var cfg string
	blocked := mode == "rule-block" || mode == "rule-wide-first" || mode == "rule-default-block" || mode == "rule-invert-default" || mode == "rule-invert-block"
	payload := []byte("wintun-test")
	probe, defaultBlock := strings.CutPrefix(mode, "default-")
	stream := probe == "tcp-opaque" || strings.HasPrefix(probe, "http-") || strings.HasPrefix(probe, "tls-")
	var parts [][]byte
	var peer *channel.Endpoint
	var flows []domainFlow
	if order, shared := strings.CutPrefix(mode, "shared-ip-"); shared {
		flows = sharedDomainFlows(t, order)
		cfg, err = checkedDomainLab(sharedDomainFixture(target), target, name)
	} else if stream {
		_, order, _ := strings.Cut(probe, "-")
		blocked = order != "first" && order != "split"
		parts = streamParts(t, probe)
		payload = bytes.Join(parts, nil)
		if !blocked {
			peer = labStreamPeer(t, target.Addr(), payload)
		}
		cfg, err = domainLabConfig(target, name, order == "ip-first", defaultBlock)
	} else if strings.HasPrefix(probe, "domain-") {
		blocked = probe != "domain-first"
		if probe != "domain-absent" {
			host := "app.example.invalid"
			if probe == "domain-miss" {
				host = "notexample.invalid"
			}
			payload = domainDatagram(t, host)
		}
		cfg, err = domainLabConfig(target, name, probe == "domain-ip-first", defaultBlock)
	} else if strings.HasPrefix(mode, "rule-") {
		cfg, err = labScenarioConfig(target, name, mode)
	} else {
		cfg, err = packetConfig(target, name)
	}
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	closed := make(chan error, 1)
	transport := make(chan net.Conn, 1)
	server := labGateway(t, &calls, closed, transport, target.Addr(), blocked, payload, peer, flows)
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	x509.SetFallbackRoots(roots)
	var controls atomic.Int32
	client := newClientControlled(target, name, func(_ int) error { controls.Add(1); return nil })
	client.SetDefaultInterface(nic.Name, nic.Index)
	defer func() {
		if err := client.Stop(); err != nil {
			t.Error("cleanup failed", err)
		}
		for deadline := time.Now().Add(12 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			if _, err := net.InterfaceByName(name); err != nil && routeIndex(t, target) == 0 {
				if mode == "traffic" {
					if readTraffic(target).id != "" {
						t.Error("traffic counter survived withdrawal")
					}
					t.Log("traffic: counters unavailable after withdrawal")
				}
				t.Log("adapter and /32 withdrawn")
				return
			}
		}
		t.Error("adapter or route remained after stop")
	}()
	if err = client.StartResolved(server.Listener.Addr().String(), "127.0.0.1", "lab-user", "lab-password", cfg); err != nil {
		t.Fatalf("local startup: %v", err)
	}
	iface, err := net.InterfaceByName(name)
	if err != nil {
		t.Fatal(err)
	}
	if controls.Load() != 1 || calls.Load() != 4 || routeIndex(t, target) != uint32(iface.Index) {
		t.Fatal("missing verified handshake or capture route")
	}
	t.Log("3 POST, 1 CONNECT, verified TLS, Wintun active and /32 installed")
	checkDefaults(t, baseline, "connected")
	var meter trafficMeter
	if mode == "traffic" {
		sample := readTraffic(target)
		if sample.id == "" {
			t.Fatal("missing Wintun counters")
		}
		meter.observe(time.Now(), sample)
	}
	if len(flows) > 0 {
		for _, flow := range flows {
			if !ownsRoute(name, target) {
				t.Fatal("lost route before shared-IP probe")
			}
			checkUDP(t, target.Addr(), flow.blocked, flow.packet)
			if !ownsRoute(name, target) || calls.Load() != 4 || controls.Load() != 1 {
				t.Fatal("shared-IP session changed")
			}
			select {
			case <-client.ForegroundSessionClosed():
				t.Fatal("shared-IP tunnel closed")
			default:
			}
		}
	} else if stream {
		checkStream(t, target, name, blocked, parts, strings.HasSuffix(mode, "-incomplete"))
		if !blocked {
			t.Log(mode, "TCP payload echoed through Wintun and CSTP")
		}
	} else {
		checkUDP(t, target.Addr(), blocked, payload)
	}
	if blocked {
		if !ownsRoute(name, target) {
			t.Fatal("capture route lost during rejection")
		}
		select {
		case <-client.ForegroundSessionClosed():
			t.Fatal("transport ended during rejection")
		default:
		}
	} else if !stream && len(flows) == 0 {
		if mode == "domain-first" {
			t.Log("domain-first: synthetic QUIC initial echoed on numeric destination")
		}
		t.Log("UDP echo through Wintun, gVisor, VPNBridge and CSTP")
	}
	if mode == "traffic" {
		// Allow NDIS to refresh its snapshot before computing a single delta.
		for range 20 {
			time.Sleep(100 * time.Millisecond)
			sample := readTraffic(target)
			if sample.id != meter.last.id {
				t.Fatal("traffic interface changed")
			}
			if sample.down > meter.last.down && sample.up > meter.last.up {
				meter.observe(time.Now(), sample)
				break
			}
		}
		if !meter.live || meter.partial || meter.downRate <= 0 || meter.upRate <= 0 || meter.down < 11 || meter.up < 11 {
			t.Fatal("traffic deltas missing after echo")
		}
		t.Log("traffic: Wintun upload and download rates and totals verified")
	}
	if strings.HasPrefix(mode, "rule-") && !blocked {
		t.Log(mode, "verified VPN echo with alternate path rejected")
	}
	if mode == "scene-reuse" {
		c, store := switchStore(t, server.Listener.Addr().String())
		if c.selected().server != server.Listener.Addr().String() || c.selected().id != "selected" {
			t.Fatal("session endpoint mismatch")
		}
		view := trayView{phase: trayOnline, since: time.Now()}
		live := func() bool {
			select {
			case <-client.ForegroundSessionClosed():
				return false
			default:
			}
			return switchInterface(target) == name && calls.Load() == 4 && controls.Load() == 1
		}
		if _, err := c.proposeSwitch(view, "other"); !errors.Is(err, errSwitchLogin) {
			t.Fatal("cross-line selection allowed")
		}
		proposal, err := c.proposeSwitch(view, "shared")
		if err != nil {
			t.Fatal(err)
		}
		after, err := proposal.confirm(c, view, store, live)
		if err != nil || after.active != "shared" || after.automatic || !live() {
			t.Fatal("selection failed", err)
		}
		testUDP(t, target.Addr())
		if !live() {
			t.Fatal("session changed during selection")
		}
		t.Log("same-line scene selection: UDP echo before and after, same adapter, one CONNECT")
	}
	if mode == "peer-close" {
		done := client.ForegroundSessionClosed()
		select {
		case <-done:
			t.Fatal("session already ended before peer close")
		default:
		}
		// Interrupt the server side only after the UDP echo has arrived.
		select {
		case conn := <-transport:
			if err := conn.Close(); err != nil {
				t.Fatal(err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("missing gateway connection")
		}
		select {
		case <-done:
			t.Log("foreground client observed gateway close")
		case <-time.After(10 * time.Second):
			t.Fatal("session did not signal gateway close")
		}
		if err = client.Stop(); err != nil {
			t.Fatal(err)
		}
		if calls.Load() != 4 {
			t.Fatal("unexpected second login after gateway close")
		}
		return
	}
	if os.Getenv("XDIAL_LAB_CHILD") == "timed-stop" {
		if routeAvailable(target) {
			t.Fatal("occupied target accepted")
		}
		started := time.Now()
		if err = verifyAndStop(t.Context(), client, name, target); err != nil {
			t.Fatal(err)
		}
		if time.Since(started) < 5*time.Second || !withdrawn(name, target) {
			t.Fatal("unverified timed stop")
		}
		t.Log("five-second session ended and verified adapter and route removal")
	} else if strings.HasPrefix(mode, "tray-") || mode == "steady" || mode == "outage" || mode == "uplink-change" || mode == "resume" || mode == "transient" {
		// Simulate the lifetime handle with a manual-reset event. No UAC or UI.
		var session traySession
		defer session.close()
		if err = session.create("lab-" + rand.Text()); err != nil {
			t.Fatal(err)
		}
		session.proc, err = windows.CreateEvent(nil, 1, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		end := session.stop
		if mode == "tray-exit" {
			end = session.proc
		}
		// Read a real route on the disposable host. Inject only the observed
		// path for outage and handoff, never alter the host uplink or power state.
		read := gatewayPath(netip.MustParseAddr("127.0.0.1"), 0)
		original := read()
		if !original.valid() {
			t.Fatal("loopback path unavailable")
		}
		var fault atomic.Int32
		sample := func() networkPath {
			p := read()
			switch fault.Load() {
			case 1:
				return networkPath{}
			case 2:
				p.luid++
			}
			return p
		}
		ctx, cancel := context.WithTimeout(t.Context(), 48*time.Second)
		defer cancel()
		result := make(chan error, 1)
		go func() { result <- session.supervise(ctx, client, name, target, original, sample) }()
		ready, waitErr := windows.WaitForSingleObject(session.ready, 5000)
		var d diagnostics
		d.record(requestLaunch, time.Now())
		d.record(workerStarted, time.Now())
		session.observe(&d, time.Now())
		var signalErr error
		want := uint32(0)
		switch mode {
		case "outage":
			fault.Store(1)
			want = exitOffline
		case "uplink-change":
			fault.Store(2)
			want = exitMoved
		case "tray-peer-close":
			want = exitLost
			select {
			case conn := <-transport:
				signalErr = conn.Close()
			case <-time.After(2 * time.Second):
				signalErr = errLost
			}
		default:
			if mode == "steady" {
				time.Sleep(30 * time.Second)
				testUDP(t, target.Addr())
				t.Log("steady: echo after 30 seconds idle on original session")
			}
			if mode == "resume" || mode == "transient" {
				if mode == "resume" {
					if windows.SetEvent(session.resume) != nil {
						t.Fatal("resume event")
					}
				} else {
					fault.Store(1)
				}
				if r, e := windows.WaitForSingleObject(session.checking, 3000); e != nil || r != windows.WAIT_OBJECT_0 || session.readyToSelect() {
					t.Fatal("missing checking guard")
				}
				session.observe(&d, time.Now())
				fault.Store(0)
				if r, e := windows.WaitForSingleObject(session.restored, 3000); e != nil || r != windows.WAIT_OBJECT_0 || !session.readyToSelect() {
					t.Fatal("missing recovery")
				}
				session.observe(&d, time.Now())
				if !d.seen(pathChecking) || !d.seen(pathRestored) {
					t.Fatal("missing recovery milestones")
				}
				testUDP(t, target.Addr())
				t.Log(mode, "injected event: original session echo after recovery")
			}
			signalErr = windows.SetEvent(end)
			d.record(stopRequested, time.Now())
		}
		superviseErr := <-result
		session.observe(&d, time.Now())
		code := d.finish(uint32(trayExit(superviseErr)), time.Now())
		if waitErr != nil || ready != windows.WAIT_OBJECT_0 || signalErr != nil || code != want || !d.seen(routeReady) || !d.seen(cleanupVerified) || ctx.Err() != nil || !withdrawn(name, target) {
			t.Fatal("tray session verification failed", waitErr, signalErr, superviseErr)
		}
		t.Log("diagnostic readiness and cleanup confirmed", mode, code)
		if mode == "tray-peer-close" {
			if calls.Load() != 4 {
				t.Fatal("unexpected second login")
			}
			return
		}
		t.Log("tray readiness, stop and withdrawal verified", mode)
	} else if err = client.Stop(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
		if len(flows) > 0 {
			t.Log(mode, "shared IP: three independent QUIC initials, only allowed packets reached the gateway in one session")
		} else if blocked && stream {
			t.Log(mode, "TCP closed, gateway observed no target packet before EOF")
		} else if blocked {
			t.Log(mode, "captured UDP blocked, gateway observed no target datagram before EOF")
		}
		t.Log("gateway observed transport closure")
	case <-time.After(8 * time.Second):
		t.Fatal("missing peer close")
	}
	if calls.Load() != 4 {
		t.Fatal("unexpected second login")
	}
}

func readDefaults(t *testing.T) ipv4Defaults {
	t.Helper()
	rows, err := winipcfg.GetIPForwardTable2(windows.AF_INET)
	if err != nil {
		t.Fatal("cannot read IPv4 routes", err)
	}
	routes := make(ipv4Defaults)
	for _, row := range rows {
		if row.DestinationPrefix.Prefix().Bits() != 0 {
			continue
		}
		iface, err := row.InterfaceLUID.IPInterface(windows.AF_INET)
		if err != nil || iface.InterfaceIndex != row.InterfaceIndex {
			t.Fatal("cannot match IPv4 default route to its interface")
		}
		path := defaultPath{uint64(row.InterfaceLUID), row.InterfaceIndex, row.NextHop.Addr()}
		if _, duplicate := routes[path]; duplicate || !path.nextHop.Is4() {
			t.Fatal("ambiguous IPv4 default route")
		}
		routes[path] = pathCost{row.Metric, iface.Metric, iface.UseAutomaticMetric}
	}
	if len(routes) == 0 {
		t.Fatal("no IPv4 defaults to compare")
	}
	return routes
}

func checkDefaults(t *testing.T, baseline ipv4Defaults, stage string) {
	t.Helper()
	changed, err := compareDefaults(baseline, readDefaults(t))
	if err != nil {
		t.Fatal(stage, err)
	}
	t.Logf("%s: IPv4 defaults and minimum-cost set stable, automatic metric changes on %d routes", stage, changed)
}

func runLabChild(t *testing.T, mode string) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 110*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestWintunLab$", "-test.timeout=100s", "-test.v")
	cmd.Env = append(os.Environ(), "XDIAL_LAB_CHILD="+mode, "GODEBUG="+os.Getenv("GODEBUG")+",x509usefallbackroots=1")
	out, err := cmd.CombinedOutput()
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "lab_windows_test.go:") {
			t.Log(strings.TrimSpace(line))
		}
	}
	if err != nil {
		t.Fatal("isolated test failed", err)
	}
}

func routeIndex(t *testing.T, target netip.Prefix) uint32 {
	t.Helper()
	rows, err := winipcfg.GetIPForwardTable2(windows.AF_INET)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.DestinationPrefix.Prefix() == target {
			return r.InterfaceIndex
		}
	}
	return 0
}
func testUDP(t *testing.T, addr netip.Addr) {
	t.Helper()
	checkUDP(t, addr, false, []byte("wintun-test"))
}
func checkUDP(t *testing.T, addr netip.Addr, blocked bool, payload []byte) {
	t.Helper()
	conn, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(netip.AddrPortFrom(addr, 12345)))
	if err != nil {
		t.Fatal(err)
	}
	// Keep earlier sockets bound until the case ends so each probe gets
	// a distinct local port even when all destinations are identical.
	t.Cleanup(func() { conn.Close() })
	if !conn.LocalAddr().(*net.UDPAddr).IP.Equal(net.ParseIP("198.18.0.1")) {
		t.Fatal("unexpected source interface")
	}
	if err = conn.SetDeadline(time.Now().Add(12 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Write(payload); err != nil {
		t.Fatal(err)
	}
	if blocked {
		if err = conn.SetReadDeadline(time.Now().Add(1500 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		var b [64]byte
		n, e := conn.Read(b[:])
		if n != 0 || (!errors.Is(e, os.ErrDeadlineExceeded) && !errors.Is(e, windows.WSAECONNRESET)) {
			t.Fatal("unexpected block result", n, e)
		}
		return
	}
	var buf [1500]byte
	n, err := conn.Read(buf[:])
	if err != nil || !bytes.Equal(buf[:n], payload) {
		t.Fatal("UDP echo missing", err)
	}
}
func labGateway(t *testing.T, calls *atomic.Int32, closed chan<- error, transport chan<- net.Conn, dst netip.Addr, blocked bool, payload []byte, peer *channel.Endpoint, flows []domainFlow) *httptest.Server {
	token := rand.Text()
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		step := calls.Add(1)
		if r.Method == "POST" {
			var f struct {
				User *string `xml:"auth>username"`
				Pass *string `xml:"auth>password"`
			}
			if xml.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&f) != nil {
				t.Error("invalid XML")
				w.WriteHeader(400)
				return
			}
			switch {
			case step == 1 && f.User == nil && f.Pass == nil:
				io.WriteString(w, `<config-auth type="auth-request"><auth><form action="/auth"><input name="username" type="text"/></form></auth></config-auth>`)
			case step == 2 && f.User != nil && *f.User == "lab-user" && f.Pass == nil:
				io.WriteString(w, `<config-auth type="auth-request"><auth><form action="/auth"><input name="password" type="password"/></form></auth></config-auth>`)
			case step == 3 && f.User == nil && f.Pass != nil && *f.Pass == "lab-password":
				http.SetCookie(w, &http.Cookie{Name: "webvpn", Value: token, Secure: true, HttpOnly: true})
				io.WriteString(w, `<config-auth type="complete"/>`)
			default:
				t.Error("unexpected form step", step)
				w.WriteHeader(403)
			}
			return
		}
		if step != 4 || r.Method != "CONNECT" || r.Header.Get("Cookie") != "webvpn="+token {
			t.Error("invalid tunnel request")
			w.WriteHeader(403)
			return
		}
		c, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		if err = c.SetDeadline(time.Now().Add(60 * time.Second)); err != nil {
			t.Error(err)
			return
		}
		fmt.Fprint(rw, "HTTP/1.1 200 OK\r\nX-CSTP-Address: 192.0.2.2\r\nX-CSTP-Netmask: 255.255.255.0\r\nX-CSTP-DNS: 192.0.2.53\r\nX-CSTP-MTU: 1399\r\n\r\n")
		if err = rw.Flush(); err != nil {
			t.Error(err)
			return
		}
		transport <- c
		closed <- echoLab(rw, dst, blocked, payload, peer, flows)
	}))
}
func echoLab(rw *bufio.ReadWriter, dst netip.Addr, blocked bool, payload []byte, peer *channel.Endpoint, flows []domainFlow) error {
	var mu sync.Mutex
	send := func(kind byte, data []byte) error {
		mu.Lock()
		defer mu.Unlock()
		header := [8]byte{'S', 'T', 'F', 1, 0, 0, kind, 0}
		binary.BigEndian.PutUint16(header[4:], uint16(len(data)))
		if _, err := rw.Write(header[:]); err != nil {
			return err
		}
		if _, err := rw.Write(data); err != nil {
			return err
		}
		return rw.Flush()
	}
	if peer != nil {
		stop := pumpStream(peer, send)
		defer stop()
	}
	var h [8]byte
	echoed := false
	allowed := allowedDomainPackets(flows)
	for {
		if _, err := io.ReadFull(rw, h[:]); err != nil {
			if err == io.EOF && len(allowed) > 0 {
				return errors.New("missing allowed datagram")
			}
			if err == io.EOF && (echoed || blocked || peer != nil) {
				return nil
			}
			return err
		}
		if string(h[:4]) != "STF\x01" {
			return errors.New("unexpected CSTP frame")
		}
		b := make([]byte, binary.BigEndian.Uint16(h[4:6]))
		if _, err := io.ReadFull(rw, b); err != nil {
			return err
		}
		switch h[6] {
		case 3:
			h[6] = 4
		case 0:
			if blocked && len(b) >= 20 && bytes.Equal(b[16:20], dst.AsSlice()) {
				return errors.New("blocked target reached gateway")
			}
			if peer != nil {
				if len(b) >= 40 && b[0] == 0x45 && b[9] == 6 && bytes.Equal(b[16:20], dst.AsSlice()) {
					injectStream(peer, b)
				}
				continue
			}
			if len(flows) > 0 && len(b) >= 20 && bytes.Equal(b[16:20], dst.AsSlice()) {
				if len(b) < 28 || b[0] != 0x45 || b[9] != 17 || binary.BigEndian.Uint16(b[22:24]) != 12345 || len(allowed) == 0 || !bytes.Equal(b[28:], allowed[0]) {
					return errors.New("unexpected shared-IP gateway packet")
				}
				payload = allowed[0]
				allowed = allowed[1:]
			}
			if len(b) < 28 || b[0] != 0x45 || b[9] != 17 || !bytes.Equal(b[16:20], dst.AsSlice()) || binary.BigEndian.Uint16(b[22:24]) != 12345 || !bytes.Equal(b[28:], payload) {
				continue
			}
			for i := 12; i < 16; i++ {
				b[i], b[i+4] = b[i+4], b[i]
			}
			for i := 20; i < 22; i++ {
				b[i], b[i+2] = b[i+2], b[i]
			}
			echoed = true
		default:
			continue
		}
		if err := send(h[6], b); err != nil {
			return err
		}
	}
}

// Use ordinary OS sockets for DNS and HTTPS, with neither a proxy nor a
// bridge dialer. Send queries exclusively to the disposable tunnel peer.
func testSystemVPN(t *testing.T, baseline ipv4Defaults) {
	target := netip.MustParsePrefix("10.253.255.241/32")
	if !routeAvailable(target) {
		t.Fatal("existing lab route")
	}
	mode := os.Getenv("XDIAL_LAB_CHILD")
	transport := make(chan net.Conn, 1)
	include := "10.253.255.241/255.255.255.255"
	open := systemOpener(openSystem)
	other := netip.MustParsePrefix("10.253.255.242/32")
	if mode == "system-no-route" || mode == "system-no-dns" {
		if !routeAvailable(other) {
			t.Fatal("existing lab route")
		}
		open = systemWithScope([]netip.Prefix{other})
		if mode == "system-no-dns" {
			include = "10.253.255.240/255.255.255.248"
		}
	}
	if mode == "system-once" {
		if !routeAvailable(other) {
			t.Fatal("existing alternate test route")
		}
		include = "10.253.255.240/255.255.255.248"
	}
	if mode == "system-scene" {
		include = "10.253.255.240/255.255.255.248"
		p := scopedFixture()
		p.RuleSets[0].CIDRs = []string{target.String()}
		p.Scenarios[0].Bindings = p.Scenarios[0].Bindings[:1]
		p.Scenarios[0].Bindings[0].LineID = "one"
		p.Scenarios[0].DefaultLineID = "direct"
		scope, err := sceneVPNPrefixes(p)
		if err != nil || len(scope) != 1 || scope[0] != target {
			t.Fatal("scene scope", err)
		}
		open = systemWithScope(scope)
	}
	srv, roots, calls := accountLabServerObserved(t, target.Addr().As4(), "10.253.255.240", "X-CSTP-Split-Include: "+include+"\r\n", transport)
	if mode == "system-conflict" {
		// Feed a synthetic competing observation into the real periodic check.
		// No change is made to another adapter or its routes.
		open = func(ctx context.Context, s *session.ConnSession, gateway netip.Addr) loginResult {
			return openSystemObserved(ctx, s, gateway, nil, func(a *systemAdapter) error {
				if err := a.health(); err != nil {
					return err
				}
				return a.plan.checkRoutes(a.plan.routes, []netip.Prefix{target})
			})
		}
	}
	endpoint := srv.Listener.Addr().String()
	if mode == "system-once" {
		// Exercise the tray's mapped record without launching a worker. Only the
		// ephemeral loopback listener may be used for this synthetic connection.
		payload := oneSessionPayload(t, endpoint, target, other)
		var sender traySession
		defer sender.close()
		id := fmt.Sprintf("%d-%s", os.Getpid(), rand.Text())
		if args, err := sender.systemArgs(id, payload); err != nil || args != "-system-line-worker "+id {
			t.Fatal("F10 gateway handoff", err)
		}
		raw, err := readGateway(id)
		sender.releaseGateway()
		if err != nil || raw != payload {
			t.Fatal("changed gateway record", err)
		}
		host, scope, err := parseGateway(raw)
		if err != nil || host != endpoint || len(scope) != 1 || scope[0] != target {
			t.Fatal("unexpected temporary scene scope", err)
		}
		endpoint = host
		open = systemWithScope(scope)
	}
	result := connectTunnel(t.Context(), endpoint, "synthetic", "test-password", open)
	if mode == "system-no-route" || mode == "system-no-dns" {
		if result.session != nil {
			result.session.close()
			t.Fatal("unexpected adapter session")
		}
		cause, reason := errSystemScope, outsideInclude
		if mode == "system-no-dns" {
			cause, reason = errSystemDNS, outsideScene
		}
		if result.issue == nil || result.issue.cause != cause || result.issue.reasons != reason || result.status != result.issue.advice() {
			t.Fatal("missing plan diagnosis")
		}
		if calls.Load() != 3 || !routeAvailable(target) || !routeAvailable(other) {
			t.Fatal("unexpected login count or residual route")
		}
		checkDefaults(t, baseline, "system plan rejected")
		t.Log("plan rejected before adapter, no extra authentication or residual route", mode)
		return
	}
	w := result.session
	if w == nil {
		t.Fatal(result.status)
	}
	defer w.close()
	checkDefaults(t, baseline, "system VPN active")
	if routeIndex(t, target) == 0 || w.systemPlan == nil || len(w.systemPlan.routes) != 1 || w.systemPlan.routes[0] != target || w.systemPlan.coverage.scoped != (mode == "system-scene" || mode == "system-once") || len(w.route.servers) != 1 || w.route.servers[0] != target.Addr() {
		t.Fatal("missing route or DNS")
	}
	if mode == "system-once" && (!routeAvailable(other) || w.systemPlan.excludedBy(other.Addr()) != outsideScene || w.systemPlan.matchingRoutes("10.253.255.240/29") != target.String()) {
		t.Fatal("saved scene route captured")
	}
	if mode == "system-once" {
		if w.systemPlan.excludedRanges("10.253.255.240/29") != "场景范围外 · 7 个地址\r\n10.253.255.240/32\r\n10.253.255.242/31\r\n10.253.255.244/30" {
			t.Fatal("wrong connected exclusions")
		}
		query := target.Addr().String() + "," + other.String() + "," + target.String()
		if w.systemPlan.matchingRoutes(query) != target.String() || !strings.Contains(w.systemPlan.explainTarget(query), "部分接入 · 1 / 2") || w.systemPlan.excludedRanges(query) != "场景范围外 · 1 个地址\r\n"+other.String() {
			t.Fatal("connected multi-target coverage mismatch")
		}
		t.Log("F10 connected multi-target lookup verified one installed route and one excluded address")
		t.Log("F10 connected exclusions verified seven addresses outside the selected scene")
	}
	if mode == "system-peer-close" || mode == "system-conflict" {
		want := errSystemOverlap
		if mode == "system-peer-close" {
			want = errSystemPeer
			select {
			case c := <-transport:
				c.Close()
			case <-time.After(time.Second):
				t.Fatal("no synthetic transport")
			}
		}
		select {
		case <-w.done:
		case <-time.After(15 * time.Second):
			t.Fatal("missing automatic cleanup")
		}
		if w.cleanupFailed() || !routeAvailable(target) || w.stopCause() != want || calls.Load() != 3 {
			t.Fatal("unexpected stop", w.endedStatus(), calls.Load())
		}
		w.close()
		w.close()
		t.Log("system VPN unexpected stop verified before manual close, no extra authentication, adapter and route removed", mode)
		return
	}
	if mode == "system-browser" {
		checkSystemBrowser(t, w, target.Addr())
		w.close()
		if w.cleanupFailed() || !routeAvailable(target) || calls.Load() != 3 {
			t.Fatal("browser cleanup or authentication count")
		}
		return
	}
	client := dns.Client{Net: "udp4", Timeout: 3 * time.Second}
	for i, name := range []string{"app.example.com.", "target.example.com."} {
		answer, _, err := client.Exchange(new(dns.Msg).SetQuestion(name, dns.TypeA), net.JoinHostPort(w.route.servers[0].String(), "53"))
		if err != nil || len(answer.Answer) != 1 {
			t.Fatal("system DNS transport", err)
		}
		if i == 0 {
			if c, ok := answer.Answer[0].(*dns.CNAME); !ok || c.Target != "target.example.com." {
				t.Fatal("wrong alias")
			}
		} else if a, ok := answer.Answer[0].(*dns.A); !ok || a.A.String() != target.Addr().String() {
			t.Fatal("wrong address")
		}
	}
	if mode == "system-once" {
		// One UDP exchange per synthetic outcome. No resolver fallback or retry.
		for _, tc := range []struct {
			name      string
			code      int
			truncated bool
		}{
			{"missing.xdial.test.", dns.RcodeNameError, false},
			{"failure.xdial.test.", dns.RcodeServerFailure, false},
			{"refused.xdial.test.", dns.RcodeRefused, false},
			{"truncated.xdial.test.", dns.RcodeSuccess, true},
		} {
			answer, _, err := client.Exchange(new(dns.Msg).SetQuestion(tc.name, dns.TypeA), net.JoinHostPort(w.route.servers[0].String(), "53"))
			if err != nil || answer.Rcode != tc.code || answer.Truncated != tc.truncated {
				t.Fatal("wrong synthetic DNS response", err)
			}
		}
	}
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 4 * time.Second}, "tcp4", net.JoinHostPort(target.Addr().String(), "443"), &tls.Config{ServerName: "app.example.com", RootCAs: roots})
	if err != nil {
		t.Fatal("OS TCP/TLS", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(4 * time.Second))
	io.WriteString(conn, "GET /probe HTTP/1.1\r\nHost: app.example.com\r\n\r\n")
	page, e := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: "GET"})
	if e != nil {
		t.Fatal(e)
	}
	data, e := io.ReadAll(page.Body)
	page.Body.Close()
	conn.Close()
	if e != nil || string(data) != "hello" || calls.Load() != 3 || w.stats().UpBytes == 0 || w.stats().DownBytes == 0 {
		t.Fatal("missing tunnel response or extra login")
	}
	if w.systemDNS.byServer[0].queries.Load() < 2 || w.systemDNS.byServer[0].replies.Load() < 2 || !strings.Contains(w.systemDNS.details(*w.systemPlan), target.Addr().String()+" → "+target.String()) {
		t.Fatal("missing DNS server counters or route")
	}
	if w.systemDNS.queries.Load() < 2 || w.systemDNS.replies.Load() < 2 {
		t.Fatal("missing tunnel DNS counters")
	}
	w.close()
	if w.cleanupFailed() || !routeAvailable(target) {
		t.Fatal("system cleanup unverified")
	}
	if mode == "system-once" {
		if !routeAvailable(other) || calls.Load() != 3 {
			t.Fatal("unexpected residual route or extra authentication")
		}
		c := &w.systemDNS.byServer[0]
		if c.nameError.Load() == 0 || c.serverFailure.Load() == 0 || c.refused.Load() == 0 || c.truncated.Load() == 0 {
			t.Fatal("missing synthetic DNS classifications")
		}
		t.Log("F10 per-server DNS errors and truncation verified")
		t.Log("F10 temporary scene mapping verified, saved scene route excluded")
	}
	t.Log("system VPN OS UDP DNS and TCP HTTPS verified, adapter and route removed")
}

// Ask Winsock to choose its DNS server, then let Edge resolve a different
// synthetic name. No proxy, resolver mapping, custom root or user profile.
func checkSystemBrowser(t *testing.T, w *webSession, want netip.Addr) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("hosted Windows lab only")
	}
	before := w.systemDNS.replies.Load()
	var result *syscall.AddrinfoW
	if err := syscall.GetAddrInfoW(wide("resolver.xdial.test."), nil, &syscall.AddrinfoW{Family: windows.AF_INET, Socktype: windows.SOCK_STREAM}, &result); err != nil {
		t.Fatal("Winsock DNS lookup failed", err)
	}
	defer syscall.FreeAddrInfoW(result)
	if result == nil || result.Addr == nil || result.Family != windows.AF_INET || result.Addrlen < 16 || netip.AddrFrom4((*windows.RawSockaddrInet4)(unsafe.Pointer(result.Addr)).Addr) != want || w.systemDNS.replies.Load() <= before {
		t.Fatal("Winsock did not use tunnel DNS")
	}
	t.Log("Winsock selected tunnel DNS for synthetic name")
	exe := edgePath()
	if exe == "" {
		t.Fatal("Edge unavailable for system VPN check")
	}
	before = w.systemDNS.replies.Load()
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--user-data-dir="+t.TempDir(), "--no-first-run", "--disable-background-networking", "--headless", "--dump-dom", "http://browser.xdial.test:8080/page")
	cmd.WaitDelay = 3 * time.Second
	out, err := cmd.Output()
	if err != nil || !bytes.Contains(out, []byte("<p>xdial-system-page-loaded</p>")) || w.systemDNS.replies.Load() <= before {
		t.Fatal("Edge DNS or synthetic page not verified", err)
	}
	t.Log("Edge resolved a second name and loaded the synthetic HTTP page via Wintun")
}
