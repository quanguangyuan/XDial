package main

import (
	"context"
	"crypto/x509"
	"flag"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/kafeifei/xdial/core/engine"
	"golang.org/x/sys/windows"
	"sslcon/auth"
	"sslcon/session"
)

func TestAccountHiddenWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var calls atomic.Int32
	d := loginDialog{verify: func(_ context.Context, server, user, pass string) loginResult {
		calls.Add(1)
		if server != "lab.invalid:8443" || user != "lab-user" || pass != "  synthetic  " {
			return loginResult{status: loginRejected}
		}
		return loginResult{status: loginConnected}
	}}
	loginWindow = &d
	defer func() { loginWindow = nil }()
	tpl := d.template()
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance); err != nil {
		t.Fatal(err)
	}
	h, _, err := user32.NewProc("CreateDialogIndirectParamW").Call(uintptr(instance), uintptr(unsafe.Pointer(&tpl[0])), 0, loginCallback, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer func() {
		user32.NewProc("DestroyWindow").Call(h)
		if d.font != 0 {
			gdi.NewProc("DeleteObject").Call(d.font)
		}
	}()
	ui := settingsDialog{hwnd: h}
	if v, _, _ := user32.NewProc("IsWindowVisible").Call(h); v != 0 || ui.send(loginPassword, 0xd2, 0, 0) == 0 {
		t.Fatal("unexpected visible window or unmasked field")
	}
	d.submit()
	if d.pending != nil {
		t.Fatal("empty submission")
	}
	ui.label(loginServer, "lab.invalid:8443")
	ui.label(loginUser, "lab-user")
	ui.label(loginPassword, "  synthetic  ")
	d.submit()
	d.submit()
	select {
	case result := <-d.pending:
		if result.status != loginConnected {
			t.Fatal("wrong fields")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("missing result")
	}
	if calls.Load() != 1 {
		t.Fatal("duplicate submission")
	}
	for _, id := range []uintptr{loginUser, loginPassword} {
		if s, ok := formText(ui.ctrl(id)); !ok || s != "" {
			t.Fatal("uncleared field")
		}
	}
	ended := make(chan struct{})
	stopped := 0
	d.pending = nil
	d.web = &webSession{stats: func() engine.VPNBridgeStats { return engine.VPNBridgeStats{DownBytes: 2048} }, close: func() { stopped++ }}
	d.since = time.Now()
	d.showSession(true)
	d.edge = &edgeSession{proxy: &webProxy{}, exited: ended, stop: func() { stopped++ }}
	d.edge.proxy.stats.dnsErrors.Add(2)
	d.refreshSession(time.Now())
	if value, _ := formText(ui.ctrl(loginFailures)); !strings.Contains(value, "解析失败 2") {
		t.Fatal(value)
	}
	if value, _ := formText(ui.ctrl(loginTraffic)); !strings.Contains(value, "2.0 KiB") {
		t.Fatal(value)
	}
	close(ended)
	d.refreshSession(time.Now())
	if d.edge != nil || stopped != 1 || d.web == nil || calls.Load() != 1 {
		t.Fatal("browser exit lost VPN session")
	}
	d.disconnect()
	d.disconnect()
	if stopped != 2 {
		t.Fatal("duplicate cleanup")
	}
	if _, _, err := promptLocal("lab.invalid", func() bool { return true }); err != errCancelled {
		t.Fatal("cancelled worker prompted")
	}
}

// Keep the temporary loopback root local to the test child process.
func TestAccountTLSWindows(t *testing.T) {
	if os.Getenv("XDIAL_ACCOUNT_CHILD") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestAccountTLSWindows$")
		cmd.Env = append(os.Environ(), "XDIAL_ACCOUNT_CHILD=1", "GODEBUG=x509usefallbackroots=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		body, _ := io.ReadAll(io.LimitReader(r.Body, 16384))
		if r.Method != "POST" {
			if n != 3 || r.Method != "CONNECT" {
				t.Error("unexpected tunnel request")
			}
			w.WriteHeader(403)
			return
		}
		if n == 1 || n == 4 {
			if strings.Contains(string(body), "lab-password") {
				t.Error("early submission")
			}
			io.WriteString(w, "<config-auth type=\"auth-request\"><auth><form action=\"/auth\"><input name=\"username\" type=\"text\"/><input name=\"password\" type=\"password\"/></form></auth></config-auth>")
			return
		}
		if r.URL.Path != "/auth" || !strings.Contains(string(body), "lab-password") {
			t.Error("bad form reply")
		}
		if n == 2 {
			http.SetCookie(w, &http.Cookie{Name: "webvpn", Value: "synthetic", Secure: true})
			io.WriteString(w, "<config-auth type=\"complete\"/>")
			return
		}
		w.WriteHeader(403)
	}))
	defer srv.Close()
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	x509.SetFallbackRoots(roots)
	for i, want := range []string{loginTunnelFailed, loginRejected} {
		got := connectAccount(context.Background(), srv.Listener.Addr().String(), "lab-user", "lab-password")
		if got.status != want || got.session != nil || calls.Load() != int32(2*i+3) {
			t.Fatal("wrong result or retry", got, calls.Load())
		}
		if auth.Conn != nil || auth.BufR != nil || auth.WebVpnCookie != "" || session.Sess.SessionToken != "" || auth.Prof.Username != "" || auth.Prof.Password != "" {
			t.Fatal("left session data")
		}
	}
}

// Exercise the same Windows job admission path without starting Edge or
// touching an existing browser. A different local process must be refused.
func TestAccountBrowserJobWindows(t *testing.T) {
	if flag.NArg() == 1 && strings.HasPrefix(flag.Arg(0), "127.0.0.1:") {
		conn, err := net.DialTimeout("tcp4", flag.Arg(0), time.Second*3)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		var b [1]byte
		if _, err := io.ReadFull(conn, b[:]); err != nil {
			t.Fatal(err)
		}
		return
	}
	ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(job)
	addr := ln.Addr().String()
	ln.SetDeadline(time.Now().Add(10 * time.Second))
	outside, err := net.DialTimeout("tcp4", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer outside.Close()
	peer, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	if ownsBrowserSocket(job, peer) {
		t.Fatal("unrelated process admitted")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h, err := launchJob(job, []string{exe, "-test.run=^TestAccountBrowserJobWindows$", "--", addr})
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	child, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer child.Close()
	if !ownsBrowserSocket(job, child) {
		t.Fatal("job member denied")
	}
	child.Write([]byte{1})
	if rc, err := windows.WaitForSingleObject(h, 8000); err != nil || rc != windows.WAIT_OBJECT_0 {
		t.Fatal("child did not exit", err)
	}
}
