package main

import (
	"crypto/x509"
	"io"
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

	"golang.org/x/sys/windows"
	"sslcon/auth"
	"sslcon/session"
)

func TestAccountHiddenWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var calls atomic.Int32
	d := loginDialog{verify: func(server, user, pass string) string {
		calls.Add(1)
		if server != "lab.invalid:8443" || user != "lab-user" || pass != "  synthetic  " {
			return loginRejected
		}
		return loginVerified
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
		if result != loginVerified {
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
			t.Error("unexpected tunnel request")
			w.WriteHeader(403)
			return
		}
		if n == 1 || n == 3 {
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
	for i, want := range []string{loginVerified, loginRejected} {
		got := verifyAccount(srv.Listener.Addr().String(), "lab-user", "lab-password")
		if got != want || calls.Load() != int32(2*i+2) {
			t.Fatal("wrong result or retry", got, calls.Load())
		}
		if auth.Conn != nil || auth.BufR != nil || auth.WebVpnCookie != "" || session.Sess.SessionToken != "" || auth.Prof.Username != "" || auth.Prof.Password != "" {
			t.Fatal("left session data")
		}
	}
}
