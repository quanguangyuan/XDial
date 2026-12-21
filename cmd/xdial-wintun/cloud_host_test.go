package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/cloudhost"
	"github.com/kafeifei/xdial/core/config"
)

// Every test here uses fakes. Nothing dials a host or the network.

const (
	fakePassword = "ssh-secret-only-in-memory"
	fakeSSKey    = "AAAAAAAAAAAAAAAAAAAAAA==" // 16 bytes, synthetic
)

type fakeCloudSession struct {
	report   cloudhost.Report
	deployed []int
	closed   int
	fail     error
}

func (s *fakeCloudSession) Inspect(context.Context) (cloudhost.Report, error) { return s.report, nil }
func (s *fakeCloudSession) Plan(port int) (cloudhost.Plan, error) {
	return cloudhost.Plan{Port: port, Method: "2022-blake3-aes-128-gcm", Steps: []cloudhost.Step{{ID: "install", Title: "安装 sing-box"}, {ID: "service", Title: "新建代理服务"}}}, nil
}
func (s *fakeCloudSession) Deploy(_ context.Context, port int, progress func(cloudhost.Event)) (cloudhost.Result, error) {
	s.deployed = append(s.deployed, port)
	progress(cloudhost.Event{Step: "install", Status: "running"})
	progress(cloudhost.Event{Step: "install", Status: "done"})
	if s.fail != nil {
		err := s.fail
		s.fail = nil
		progress(cloudhost.Event{Step: "service", Status: "rolled_back"})
		return cloudhost.Result{}, err
	}
	progress(cloudhost.Event{Step: "service", Status: "done"})
	return cloudhost.Result{Server: "203.0.113.7", Port: port, Method: "2022-blake3-aes-128-gcm", Password: fakeSSKey}, nil
}
func (s *fakeCloudSession) Close() error { s.closed++; return nil }

type fakeCloudUI struct {
	t        *testing.T
	forms    []func([]formField) bool
	confirms []bool
	shown    []string
	saved    []catalogEdit
	progress []string
}

func (u *fakeCloudUI) form(title, hint string, f []formField, action string) bool {
	u.shown = append(u.shown, title, hint)
	for _, x := range f {
		u.shown = append(u.shown, x.Label, x.Value)
	}
	if len(u.forms) == 0 {
		u.t.Fatal("unexpected form", title)
	}
	next := u.forms[0]
	u.forms = u.forms[1:]
	return next(f)
}
func (u *fakeCloudUI) confirm(title, body string) bool {
	u.shown = append(u.shown, title, body)
	if len(u.confirms) == 0 {
		u.t.Fatal("unexpected confirmation", title)
	}
	v := u.confirms[0]
	u.confirms = u.confirms[1:]
	return v
}
func (u *fakeCloudUI) notice(title, body string) { u.shown = append(u.shown, "notice:"+title, body) }
func (u *fakeCloudUI) run(title, _ string, _ bool, work func(context.Context, func(string)) error) error {
	return work(context.Background(), func(s string) { u.progress = append(u.progress, s) })
}

// The flow clears the fields after saving, so keep a copy.
func (u *fakeCloudUI) save(e catalogEdit) error {
	e.fields = append([]formField(nil), e.fields...)
	u.saved = append(u.saved, e)
	return nil
}

func fill(values ...string) func([]formField) bool {
	return func(f []formField) bool {
		for i, v := range values {
			if i < len(f) {
				if len(f[i].Choices) > 0 {
					f[i].Selected = map[string]int{"密码": 0, "私钥": 1}[v]
				} else {
					f[i].Value = v
				}
			}
		}
		return true
	}
}

func TestCloudHostFlow(t *testing.T) {
	session := &fakeCloudSession{report: cloudhost.Report{System: "Ubuntu 24.04", Architecture: "amd64", Privilege: "root", SuggestedPort: 8443}, fail: errors.New("boom")}
	var scanned, connected []cloudhost.Target
	probes := 0
	b := cloudHostBackend{
		scan: func(_ context.Context, target cloudhost.Target) (cloudhost.HostKey, error) {
			scanned = append(scanned, target)
			return cloudhost.HostKey{Fingerprint: "SHA256:synthetic", Algorithm: "ssh-ed25519", File: "/etc/ssh/ssh_host_ed25519_key.pub"}, nil
		},
		connect: func(_ context.Context, target cloudhost.Target) (cloudHostSession, error) {
			connected = append(connected, target)
			return session, nil
		},
		probe: func(l config.Line) (cloudHostMeasurement, error) {
			probes++
			if l.SSServer != "203.0.113.7" || l.SSPass != fakeSSKey || l.Type != config.LineTypeShadowsocks {
				t.Fatal("probe got another line")
			}
			if probes == 1 {
				return cloudHostMeasurement{}, &cloudhost.Error{Code: "proxy_unreachable", Message: "经这条线路的 HTTPS 请求没有成功。"}
			}
			return cloudHostMeasurement{LatencyMS: 120, Mbps: 42.5, ExitIP: "203.0.113.7"}, nil
		},
	}
	ui := &fakeCloudUI{t: t,
		forms: []func([]formField) bool{
			fill(" 203.0.113.7 ", "22", "root", "密码"),
			fill(fakePassword),
			fill("", "100"),   // refused port
			fill("", "8443"),  // deploy fails and rolls back
			fill("", "18443"), // after the re-inspection
			fill("", " "),     // the default name
		},
		confirms: []bool{true, true, true, true, true},
	}
	name := runCloudHost(ui, b)
	if name != "云主机 · 203.0.113.7" || len(ui.saved) != 1 {
		t.Fatal("line not saved", name, len(ui.saved))
	}
	if len(scanned) != 1 || scanned[0].Password != "" || scanned[0].PrivateKey != "" || scanned[0].HostKeyFingerprint != "" {
		t.Fatal("credentials sent before the fingerprint was confirmed")
	}
	if len(connected) != 2 || connected[0].HostKeyFingerprint != "SHA256:synthetic" || connected[0].Password != fakePassword || connected[0].Host != "203.0.113.7" {
		t.Fatalf("sign-in not pinned to the confirmed key: %+v", connected)
	}
	if len(session.deployed) != 2 || session.deployed[1] != 18443 || probes != 2 || session.closed < 2 {
		t.Fatal("deploy, re-inspect or verification order", session.deployed, probes, session.closed)
	}
	for _, s := range append(ui.shown, ui.progress...) {
		if strings.Contains(s, fakePassword) || strings.Contains(s, fakeSSKey) {
			t.Fatal("secret shown in the UI:", s)
		}
	}
	if !strings.Contains(strings.Join(ui.progress, "\n"), "新建代理服务 · 已撤销") {
		t.Fatal("rollback not shown")
	}
	if !strings.Contains(strings.Join(ui.shown, "\n"), "请填写 1024–65535 之间的端口") {
		t.Fatal("port range not enforced")
	}

	// The saved edit is a normal local Shadowsocks line.
	lib, err := sampleLibrary()
	if err != nil {
		t.Fatal(err)
	}
	next, err := editLibrary(lib, ui.saved[0])
	if err != nil {
		t.Fatal(err)
	}
	raw, err := config.ProfileLibraryRuntime(next)
	if err != nil {
		t.Fatal(err)
	}
	p, err := config.ParseRuntimeProfile([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	var found *config.Line
	for i := range p.Lines {
		if p.Lines[i].Name == name {
			found = &p.Lines[i]
		}
	}
	if found == nil || found.Type != config.LineTypeShadowsocks || found.SSServer != "203.0.113.7" || found.SSPort != 18443 || found.SSMethod != "2022-blake3-aes-128-gcm" || found.SSPass != fakeSSKey || !found.Enabled {
		t.Fatalf("saved line %+v", found)
	}
	if strings.Contains(next, fakePassword) {
		t.Fatal("SSH password reached the library")
	}
	for _, sc := range p.Scenarios {
		for _, bnd := range sc.Bindings {
			if bnd.LineID == found.ID {
				t.Fatal("new line joined a scene")
			}
		}
		if sc.DefaultLineID == found.ID {
			t.Fatal("new line became a default")
		}
	}
}

func TestCloudHostStopsEarly(t *testing.T) {
	never := cloudHostBackend{
		scan: func(context.Context, cloudhost.Target) (cloudhost.HostKey, error) {
			return cloudhost.HostKey{Fingerprint: "SHA256:other"}, nil
		},
		connect: func(context.Context, cloudhost.Target) (cloudHostSession, error) {
			t.Fatal("signed in without a confirmed fingerprint")
			return nil, nil
		},
	}
	// Declining the disclosure does nothing.
	if runCloudHost(&fakeCloudUI{t: t, confirms: []bool{false}}, never) != "" {
		t.Fatal("ran without consent")
	}
	// A rejected fingerprint returns to the form; cancelling there ends.
	ui := &fakeCloudUI{t: t, confirms: []bool{true, false}, forms: []func([]formField) bool{
		fill("host.example.invalid", "2222", "admin", "密码"), fill(fakePassword),
		func([]formField) bool { return false },
	}}
	if runCloudHost(ui, never) != "" {
		t.Fatal("saved after a rejected fingerprint")
	}

	// Blocking issues stop before any plan or change.
	blocked := &fakeCloudSession{report: cloudhost.Report{Blocking: []cloudhost.Issue{{Code: "os", Message: "暂不支持这个系统"}}}}
	b := never
	b.connect = func(context.Context, cloudhost.Target) (cloudHostSession, error) { return blocked, nil }
	ui = &fakeCloudUI{t: t, confirms: []bool{true, true}, forms: []func([]formField) bool{
		fill("host.example.invalid", "22", "root", "密码"), fill(fakePassword),
		func([]formField) bool { return false },
	}}
	if runCloudHost(ui, b) != "" || len(blocked.deployed) != 0 || blocked.closed == 0 {
		t.Fatal("blocked server deployed or session kept")
	}
	if !strings.Contains(strings.Join(ui.shown, "\n"), "暂不支持这个系统") {
		t.Fatal("blocking reason hidden")
	}
}

func TestCloudHostDraft(t *testing.T) {
	var d cloudHostDraft
	f := d.serverFields()
	fill("", "22", "root", "密码")(f)
	if d.readServer(f) == nil {
		t.Fatal("empty host accepted")
	}
	fill("h.example.invalid", "70000", "root", "私钥")(f)
	if d.readServer(f) == nil {
		t.Fatal("invalid SSH port accepted")
	}
	fill("h.example.invalid", "22", "root", "私钥")(f)
	if d.readServer(f) != nil || !d.useKey {
		t.Fatal("key login not selected")
	}
	creds := d.credentialFields()
	fill("", `C:\keys\id_ed25519`, "phrase", "")(creds)
	read := func(path string) ([]byte, error) {
		if path != `C:\keys\id_ed25519` {
			return nil, errors.New("missing")
		}
		return []byte("-----BEGIN OPENSSH PRIVATE KEY-----\r\nsynthetic\r\n-----END OPENSSH PRIVATE KEY-----\r\n"), nil
	}
	if err := d.readCredentials(creds, read); err != nil || strings.Contains(d.privateKey, "\r") || d.passphrase != "phrase" {
		t.Fatal("key file not read", err)
	}
	if creds[2].Value != "" {
		t.Fatal("credential fields kept after reading")
	}
	if tg := d.target(""); tg.PrivateKey != "" || tg.Passphrase != "" || tg.Password != "" {
		t.Fatal("scan carries credentials")
	}
	if tg := d.target("SHA256:x"); tg.PrivateKey == "" || tg.Port != 22 || tg.HostKeyFingerprint != "SHA256:x" {
		t.Fatal("sign-in target")
	}
	d.forget()
	if tg := d.target("SHA256:x"); tg.PrivateKey != "" || tg.Passphrase != "" || tg.Password != "" {
		t.Fatal("credentials kept after forget")
	}
	if _, err := cloudHostEdit("x", cloudhost.Result{Server: "203.0.113.7", Port: 8443, Method: "none", Password: fakeSSKey}); err == nil {
		t.Fatal("unsupported method saved")
	}
	if _, err := cloudHostEdit("x", cloudhost.Result{Server: "203.0.113.7", Port: 8443, Method: "2022-blake3-aes-128-gcm", Password: "short"}); err == nil {
		t.Fatal("invalid key saved")
	}
}
