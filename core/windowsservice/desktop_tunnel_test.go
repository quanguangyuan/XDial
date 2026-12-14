package windowsservice

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/engine"
	"github.com/kafeifei/xdial/core/windowsdesktop"
	"github.com/kafeifei/xdial/core/windowsservice/internal/tunnel"
	"sslcon/auth"
	"sslcon/base"
	"sslcon/session"
)

// A loopback gateway issues a different session token for every test. The
// service must authenticate with synthetic credentials before using CSTP.
type loopbackIngress struct {
	UnavailableIngress
	server       *httptest.Server
	ready        chan *tunnel.Lease
	wrongName    bool
	nameRejected atomic.Bool
}

func (*loopbackIngress) Scope() string               { return "test-loopback" }
func (*loopbackIngress) Probe(context.Context) error { return nil }
func (g *loopbackIngress) Install(ctx context.Context, req IngressRequest) (IngressLease, error) {
	if req.Underlay != "fixture" || len(req.Profile) == 0 {
		return nil, errors.New("missing test profile or underlay")
	}
	addr := g.server.Listener.Addr().(*net.TCPAddr)
	if !addr.IP.IsLoopback() {
		return nil, errors.New("fixture requires loopback")
	}
	identity := addr.String()
	if g.wrongName {
		_, port, _ := net.SplitHostPort(identity)
		identity = net.JoinHostPort("mismatch.invalid", port)
	}
	lease, err := tunnel.Connect(ctx, engine.NewVPNClient(), engine.VPNConfig{
		Server: identity, DialAddress: addr.IP.String(),
		Username: "fixture-user", Password: "fixture<password>&",
	})
	if g.wrongName {
		var hostnameErr x509.HostnameError
		if !errors.As(err, &hostnameErr) {
			if lease != nil {
				lease.Withdraw(ctx)
			}
			return nil, errors.New("missing hostname check")
		}
		g.nameRejected.Store(true)
	}
	if err != nil {
		return nil, err
	}
	g.ready <- lease
	return lease, nil
}

func testDesktopStore(t *testing.T) *windowsdesktop.Store {
	t.Helper()
	store, err := windowsdesktop.LoadOrCreate(t.TempDir(), &windowsdesktop.MemoryKeys{})
	if err != nil {
		t.Fatal(err)
	}
	library, err := config.NewProfileLibrary(string(validProfile(t)))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Save(library); err != nil {
		t.Fatal(err)
	}
	return store
}

func expectedPosts(mode string) int32 {
	if mode == "peer-close" {
		return 3
	}
	return 2
}

func desktopGateway(t *testing.T, mode string, posts *atomic.Int32, request, pong, closed chan<- struct{}, echoed <-chan struct{}) *httptest.Server {
	token := rand.Text()
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var body struct {
				Type     string  `xml:"type,attr"`
				Username string  `xml:"auth>username"`
				Password *string `xml:"auth>password"`
			}
			if xml.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&body) != nil {
				t.Error("invalid authentication XML")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			switch posts.Add(1) {
			case 1:
				if r.URL.Path != "/" || body.Type != "init" || body.Username != "" || body.Password != nil {
					t.Error("unexpected initialization")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				fields := `<input type="text" name="username"/>`
				if mode != "peer-close" {
					fields += `<input type="password" name="password"/>`
				}
				io.WriteString(w, `<config-auth type="auth-request"><auth><form action="/auth">`+fields+`</form></auth></config-auth>`)
			case 2:
				if mode == "peer-close" {
					if r.URL.Path != "/auth" || body.Username != "fixture-user" || body.Password != nil {
						t.Error("expected username only")
						w.WriteHeader(400)
						return
					}
					io.WriteString(w, `<config-auth type="auth-request"><auth><form method="post" action="/auth"><input type="password" name="password"/></form></auth></config-auth>`)
					return
				}
				if r.URL.Path != "/auth" || body.Type != "auth-reply" || body.Username != "fixture-user" || body.Password == nil || *body.Password != "fixture<password>&" {
					t.Error("invalid fixture response")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if mode == "auth-denied" {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				io.WriteString(w, `<config-auth type="complete"><session-token>`+token+`</session-token></config-auth>`)
			case 3:
				if mode != "peer-close" || r.URL.Path != "/auth" || body.Username != "" || body.Password == nil || *body.Password != "fixture<password>&" {
					t.Error("unexpected password step")
					w.WriteHeader(400)
					return
				}
				http.SetCookie(w, &http.Cookie{Name: "webvpn", Value: token, Secure: true, HttpOnly: true})
				io.WriteString(w, `<config-auth type="complete"><auth id="success"/></config-auth>`)
			default:
				t.Error("authentication replayed")
				w.WriteHeader(http.StatusBadRequest)
			}
			return
		}
		if posts.Load() != expectedPosts(mode) || mode == "auth-denied" || r.Method != http.MethodConnect || r.URL.Path != "/CSCOSSLC/tunnel" || r.Header.Get("Cookie") != "webvpn="+token {
			t.Error("unexpected CSTP request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		select {
		case request <- struct{}{}:
		default:
			t.Error("duplicate CONNECT")
			return
		}
		if mode == "rejected" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		conn, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		if err := conn.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
			t.Error(err)
			return
		}
		io.WriteString(rw, "HTTP/1.1 200 OK\r\nX-CSTP-Address: 192.0.2.2\r\nX-CSTP-Netmask: 255.255.255.0\r\nX-CSTP-MTU: 1399\r\n\r\n")
		// A zero-length CSTP DPD request (3) requires a response (4).
		frame := [8]byte{'S', 'T', 'F', 1, 0, 0, 3, 0}
		rw.Write(frame[:])
		if err := rw.Flush(); err != nil {
			t.Error(err)
			return
		}
		var reply [8]byte
		frame[6] = 4
		if _, err := io.ReadFull(rw, reply[:]); err != nil || reply != frame {
			t.Errorf("invalid DPD response: %v", err)
			return
		}
		pong <- struct{}{}
		if err := echoTunnelDatagram(rw); err != nil {
			t.Error(err)
			return
		}
		if mode == "peer-close" {
			select {
			case <-echoed:
			case <-t.Context().Done():
				return
			}
			if _, err := rw.Write([]byte{'S', 'T', 'F', 1, 0, 0, 5, 0}); err != nil {
				t.Error(err)
				return
			}
			if err := rw.Flush(); err != nil {
				t.Error(err)
				return
			}
		}
		if _, err := rw.ReadByte(); err != io.EOF {
			t.Errorf("expected TLS shutdown, got %v", err)
			return
		}
		closed <- struct{}{}
	}))
}

// Echo exactly one UDP packet within the TLS fixture. Swapping both endpoint
// pairs preserves the IP and UDP checksums. No host UDP socket is involved.
func echoTunnelDatagram(rw *bufio.ReadWriter) error {
	var frame [8]byte
	if _, err := io.ReadFull(rw, frame[:]); err != nil {
		return err
	}
	size := int(binary.BigEndian.Uint16(frame[4:6]))
	if string(frame[:4]) != "STF\x01" || frame[6] != 0 || size < 28 || size > 1399 {
		return errors.New("expected CSTP data frame")
	}
	pkt := make([]byte, size)
	if _, err := io.ReadFull(rw, pkt); err != nil {
		return err
	}
	if pkt[0] != 0x45 || pkt[9] != 17 ||
		!net.IP(pkt[12:16]).Equal(net.IPv4(192, 0, 2, 2)) ||
		!net.IP(pkt[16:20]).Equal(net.IPv4(192, 0, 2, 1)) ||
		binary.BigEndian.Uint16(pkt[22:24]) != 12345 || string(pkt[28:]) != "bridge-check" {
		return errors.New("unexpected tunnel datagram")
	}
	for i := 12; i < 16; i++ {
		pkt[i], pkt[i+4] = pkt[i+4], pkt[i]
	}
	for i := 20; i < 22; i++ {
		pkt[i], pkt[i+2] = pkt[i+2], pkt[i]
	}
	rw.Write(frame[:])
	rw.Write(pkt)
	return rw.Flush()
}

func checkTunnelDatagram(t *testing.T, lease *tunnel.Lease) {
	t.Helper()
	conn, err := lease.Bridge().DialUDP(nil, &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 12345})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Write([]byte("bridge-check")); err != nil {
		t.Fatal(err)
	}
	var buf [64]byte
	n, err := conn.Read(buf[:])
	if err != nil || string(buf[:n]) != "bridge-check" {
		t.Fatalf("tunnel echo failed: %v", err)
	}
	stats := lease.Bridge().Stats()
	if stats.UpPackets != 1 || stats.DownPackets != 1 {
		t.Fatalf("unexpected bridge counters up=%d down=%d", stats.UpPackets, stats.DownPackets)
	}
}

// SetFallbackRoots is process-wide and irreversible. Only the dedicated
// test process trusts the loopback fixture. System trust remains untouched.
func exerciseDesktopTunnel(t *testing.T, endpoint func(*testing.T, *Session) windowsdesktop.Service) {
	t.Helper()
	const child = "XDIAL_LOOPBACK_TEST"
	modes := []string{"wrong-hostname", "auth-denied", "rejected", "establish-and-withdraw", "peer-close"}
	if os.Getenv(child) != t.Name() {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, "-test.run=^"+t.Name()+"$", "-test.v", "-test.timeout=55s")
		cmd.Env = append(os.Environ(), child+"="+t.Name(), "GODEBUG="+os.Getenv("GODEBUG")+",x509usefallbackroots=1")
		output, err := cmd.CombinedOutput()
		// The client may log local network facts. Only report test results.
		passed := 0
		for _, line := range strings.Split(string(output), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "--- PASS: "+t.Name()+"/") {
				passed++
				t.Log(line)
			}
			if strings.HasPrefix(line, "--- FAIL: "+t.Name()+"/") || strings.Contains(line, "desktop_tunnel_test.go:") {
				t.Log(line)
			}
		}
		if err != nil || passed != len(modes) {
			t.Fatalf("isolated loopback test: %v (%d/%d cases passed)", err, passed, len(modes))
		}
		return
	}
	base.Cfg.NoDTLS = true
	var trusted bool
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			request := make(chan struct{}, 1)
			pong := make(chan struct{}, 1)
			closed := make(chan struct{}, 1)
			echoed := make(chan struct{})
			var posts atomic.Int32
			server := desktopGateway(t, mode, &posts, request, pong, closed, echoed)
			if !trusted {
				roots := x509.NewCertPool()
				roots.AddCert(server.Certificate())
				x509.SetFallbackRoots(roots)
				trusted = true
			}
			t.Cleanup(server.Close)
			ready := make(chan *tunnel.Lease, 1)
			ingress := &loopbackIngress{server: server, ready: ready, wrongName: mode == "wrong-hostname"}
			s, err := New(Options{Ingress: ingress, ReadUnderlay: func() (string, error) { return "fixture", nil }})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := s.Close(); err != nil {
					t.Error(err)
				}

				if auth.Prof.Username != "" || auth.Prof.Password != "" || auth.WebVpnCookie != "" || session.Sess.SessionToken != "" {
					t.Error("retained authentication state")
				}
			})
			ctrl := windowsdesktop.New(testDesktopStore(t), endpoint(t, s))
			view, err := ctrl.Connect(ctx)
			if ingress.wrongName {
				if !ingress.nameRejected.Load() || posts.Load() != 0 || len(request) != 0 || view.Desired || windowsdesktop.OutcomeCode(view, err) != CodeIngressInstallFailed {
					t.Fatal("wrong hostname did not stop before credentials")
				}
				return
			}
			if posts.Load() != expectedPosts(mode) {
				t.Fatalf("authentication requests=%d, code=%s", posts.Load(), view.Code)
			}
			if mode == "auth-denied" {
				if windowsdesktop.OutcomeCode(view, err) != CodeIngressInstallFailed || view.Desired || view.Phase == "connected" || len(request) != 0 {
					t.Fatal("login rejection was not terminal")
				}
				return
			}
			select {
			case <-request:
			default:
				t.Fatalf("no CONNECT, code=%s err=%v", view.Code, err)
			}
			if mode == "rejected" {
				if windowsdesktop.OutcomeCode(view, err) != CodeIngressInstallFailed || view.Desired || view.Phase == "connected" {
					t.Fatalf("rejected CONNECT: %s %s %v", view.Code, view.Phase, err)
				}
				return
			}
			if err != nil || view.Phase != "connected" || !view.Desired {
				t.Fatalf("connect: %s %s %v", view.Code, view.Phase, err)
			}
			select {
			case <-pong:
			case <-ctx.Done():
				t.Fatal("no CSTP heartbeat")
			}
			seen := ctrl.Snapshot(ctx)
			if seen.Phase != "connected" || seen.Revision != view.Revision || seen.Instance != view.Instance {
				t.Fatal("connected snapshot lost")
			}
			select {
			case <-closed:
				t.Fatal("tunnel closed before disconnect")
			default:
			}
			lease := <-ready
			checkTunnelDatagram(t, lease)
			close(echoed)
			if mode == "peer-close" {
				select {
				case <-closed:
				case <-ctx.Done():
					t.Fatal("peer close did not stop TLS")
				}
				for {
					current := ctrl.Snapshot(ctx)
					if current.ServiceUp && current.Phase == "failed" && !current.Desired && !current.CleanupRequired && current.Revision > seen.Revision {
						break
					}
					select {
					case <-ctx.Done():
						t.Fatalf("peer close left stale status: %s", current.Phase)
					case <-time.After(10 * time.Millisecond):
					}
				}
				return
			}
			view, err = ctrl.DisconnectFromView(ctx, seen)
			if err != nil || view.Phase != "disconnected" || view.Desired || view.CleanupRequired || view.Revision <= seen.Revision {
				t.Fatalf("disconnect: %s %s %v", view.Code, view.Phase, err)
			}
			select {
			case <-closed:
			case <-ctx.Done():
				t.Fatal("tunnel remained open")
			}
		})
	}
}

// Run the same service transaction on hosts without Windows named pipes.
type localEndpoint struct{ s *Session }

func (e localEndpoint) Status(ctx context.Context) (windowsdesktop.Status, error) {
	_, status, err := e.Call(ctx, "status", windowsdesktop.Status{}, "")
	return status, err
}

func (e localEndpoint) Call(ctx context.Context, op string, seen windowsdesktop.Status, profile string) (string, windowsdesktop.Status, error) {
	var payload []byte
	var err error
	if op != "status" {
		payload, err = json.Marshal(Mutation{ExpectedInstance: seen.Instance, ExpectedRevision: seen.Revision, Profile: json.RawMessage(profile)})
		if err != nil {
			return "", windowsdesktop.Status{}, err
		}
	}
	out := e.s.Handle(ctx, op, payload)
	raw, err := json.Marshal(out.Status)
	if err != nil {
		return "", windowsdesktop.Status{}, err
	}
	var status windowsdesktop.Status
	err = json.Unmarshal(raw, &status)
	return out.Code, status, err
}

func TestDesktopTunnel(t *testing.T) {
	exerciseDesktopTunnel(t, func(_ *testing.T, s *Session) windowsdesktop.Service { return localEndpoint{s} })
}
