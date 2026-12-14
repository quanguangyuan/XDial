package windowsservice

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/windowsdesktop"
	"sslcon/auth"
	"sslcon/base"
	"sslcon/session"
	"sslcon/vpn"
)

// The fixture supplies a synthetic session cookie. The real CSTP client must
// negotiate over verified loopback TLS and answer a peer liveness request.
// No login, interface, route, DNS or driver is needed.
type loopbackIngress struct {
	UnavailableIngress
	server *httptest.Server
}

func (*loopbackIngress) Scope() string               { return "test-loopback" }
func (*loopbackIngress) Probe(context.Context) error { return nil }
func (g *loopbackIngress) Install(ctx context.Context, req IngressRequest) (IngressLease, error) {
	if req.Underlay != "fixture" || len(req.Profile) == 0 {
		return nil, errors.New("missing test profile or underlay")
	}
	addr := g.server.Listener.Addr().String()
	dialer := tls.Dialer{Config: g.server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	auth.Conn = conn.(*tls.Conn)
	auth.BufR = bufio.NewReader(conn)
	auth.Prof = &auth.Profile{Scheme: "https://", HostWithPort: addr, Host: "127.0.0.1"}
	session.Sess = &session.Session{SessionToken: "loopback-only"}
	if err = auth.BeginHandshake(3 * time.Second); err == nil {
		err = vpn.SetupTunnel()
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return &tunnelLease{session.Sess.CSess}, nil
}

type tunnelLease struct{ conn *session.ConnSession }

func (l *tunnelLease) Withdraw(context.Context) error { l.conn.Close(); return nil }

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

func desktopGateway(t *testing.T, reject bool, request, pong, closed chan<- struct{}) *httptest.Server {
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.URL.Path != "/CSCOSSLC/tunnel" || r.Header.Get("Cookie") != "webvpn=loopback-only" {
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
		if reject {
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
		if _, err := rw.ReadByte(); err != io.EOF {
			t.Errorf("expected TLS shutdown, got %v", err)
			return
		}
		closed <- struct{}{}
	}))
}

// sslcon uses process globals. Keep this test serial and close the session
// before restoring its settings.
func exerciseDesktopTunnel(t *testing.T, endpoint func(*testing.T, *Session) windowsdesktop.Service) {
	t.Helper()
	oldProf, oldConn, oldReader, oldSession := auth.Prof, auth.Conn, auth.BufR, session.Sess
	oldNoTUN, oldNoDTLS := base.Cfg.NoTUN, base.Cfg.NoDTLS
	if base.GetBaseLogger() == nil {
		base.InitLog()
	}
	base.Cfg.NoTUN, base.Cfg.NoDTLS = true, true
	t.Cleanup(func() {
		auth.Prof, auth.Conn, auth.BufR, session.Sess = oldProf, oldConn, oldReader, oldSession
		base.Cfg.NoTUN, base.Cfg.NoDTLS = oldNoTUN, oldNoDTLS
	})
	for _, reject := range []bool{true, false} {
		name := "establish-and-withdraw"
		if reject {
			name = "rejected"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			request := make(chan struct{}, 1)
			pong := make(chan struct{}, 1)
			closed := make(chan struct{}, 1)
			server := desktopGateway(t, reject, request, pong, closed)
			t.Cleanup(server.Close)
			s, err := New(Options{Ingress: &loopbackIngress{server: server}, ReadUnderlay: func() (string, error) { return "fixture", nil }})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := s.Close(); err != nil {
					t.Error(err)
				}
			})
			ctrl := windowsdesktop.New(testDesktopStore(t), endpoint(t, s))
			view, err := ctrl.Connect(ctx)
			select {
			case <-request:
			default:
				t.Fatalf("no CONNECT, code=%s err=%v", view.Code, err)
			}
			if reject {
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
