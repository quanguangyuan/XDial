package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/libbox"
	"github.com/kafeifei/xdial/core/windowsdesktop"
)

const exportSecrets = `{"lines":[
 {"id":"vpn","name":"办公 VPN","type":"vpn","enabled":true,"vpn_server":"vpn.example.invalid","vpn_username":"fixture-user","vpn_password":"fixture-vpn-secret"},
 {"id":"tj","name":"Trojan","type":"trojan","enabled":true,"trojan_server":"tj.example.invalid","trojan_port":443,"trojan_password":"fixture-trojan-secret","trojan_sni":"tj.example.invalid"},
 {"id":"ss","name":"SS","type":"shadowsocks","enabled":true,"ss_server":"ss.example.invalid","ss_port":8388,"ss_method":"aes-128-gcm","ss_password":"fixture-ss-secret"},
 {"id":"vm","name":"VMess","type":"vmess","enabled":true,"vmess_server":"vm.example.invalid","vmess_port":443,"vmess_uuid":"6f1c1d2e-0000-4000-8000-fixtureuuid0"}],
 "rule_sets":[{"id":"sites","name":"办公域名","type":"manual","enabled":true,"domains":["corp.example.invalid"]},
 {"id":"hosts","name":"办公网段","type":"manual","enabled":true,"cidrs":["10.0.0.0/8"]}],
 "scenarios":[{"id":"office","name":"办公网络","default_line_id":"direct","bindings":[{"rule_set_id":"sites","line_id":"vpn"},{"rule_set_id":"hosts","line_id":"tj"}]}],
 "active_scenario_id":"office"}`

func TestExportSourceOmitsSecretsAndReimports(t *testing.T) {
	lib, err := config.NewProfileLibrary(exportSecrets)
	if err != nil {
		t.Fatal(err)
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	data, name, err := exportSource(lib, c.editorID)
	if err != nil {
		t.Fatal(err)
	}
	if name != "本机配置.json" {
		t.Fatalf("file name %q", name)
	}
	for _, secret := range []string{"fixture-user", "fixture-vpn-secret", "fixture-trojan-secret", "fixture-ss-secret", "fixtureuuid0"} {
		if bytes.Contains(data, []byte(secret)) {
			t.Fatalf("export contains %s", secret)
		}
	}
	var doc struct {
		XDial struct {
			RequiresInput bool                       `json:"requires_input"`
			ResourcesOnly bool                       `json:"resources_only"`
			Lines         map[string]json.RawMessage `json:"lines"`
		} `json:"xdial"`
	}
	if json.Unmarshal(data, &doc) != nil || !doc.XDial.RequiresInput || !doc.XDial.ResourcesOnly || len(doc.XDial.Lines) != 4 {
		t.Fatalf("not the Mac export document: %s", data)
	}
	// The Mac export of the same Profile is the same document, apart from the
	// VPN username Libbox keeps.
	var stored struct {
		Profiles []struct {
			Profile json.RawMessage `json:"profile"`
		} `json:"profiles"`
	}
	if json.Unmarshal([]byte(lib), &stored) != nil || len(stored.Profiles) != 1 {
		t.Fatal("fixture")
	}
	mac, err := libbox.ExportProfile(string(stored.Profiles[0].Profile))
	if err != nil || !strings.Contains(mac, `"vpn_username": "fixture-user"`) || strings.Replace(mac, `"vpn_username": "fixture-user"`, `"vpn_username": ""`, 1) != string(data) {
		t.Fatal("export differs from the Mac document")
	}
	// Windows import: the same preview path as 从文件导入, which refuses VPN credentials.
	_, counts, err := previewLocal(lib, "导回", data)
	if err != nil || counts.Lines != 5 || counts.Rules != 2 { // four lines plus direct
		t.Fatalf("Windows import %+v %v", counts, err)
	}
	// Mac import: Libbox ImportProfile on the same bytes.
	imported, err := libbox.ImportProfile(string(data), "auto", "mac-import", false)
	if err != nil {
		t.Fatal(err)
	}
	p, err := config.ParseProfile([]byte(imported))
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]config.Line{}
	for _, l := range p.Lines {
		lines[l.Name] = l
	}
	if l := lines["办公 VPN"]; l.VPNServer != "vpn.example.invalid" || l.VPNUsername != "" || l.VPNPassword != "" {
		t.Fatalf("VPN line %+v", l)
	}
	if l := lines["Trojan"]; l.TrojanServer != "tj.example.invalid" || l.TrojanPort != 443 || l.TrojanPassword != "" {
		t.Fatalf("Trojan line %+v", l)
	}
	if len(p.RuleSets) != 2 || len(p.Scenarios) != 0 {
		t.Fatalf("rules %d scenes %d", len(p.RuleSets), len(p.Scenarios))
	}
	if _, _, err = exportSource(lib, "missing"); err == nil {
		t.Fatal("exported an unknown source")
	}
}

func TestExportFileName(t *testing.T) {
	for in, want := range map[string]string{"办公": "办公.json", `a/b:c*?`: "a_b_c__.json", "  ": "未命名.json", "x. ": "x.json"} {
		if got := exportFileName(in); got != want {
			t.Fatalf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestWriteExport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeExport(path, []byte(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != `{"a":1}` {
		t.Fatalf("content %q", got)
	}
	for _, bad := range []string{"relative.json", filepath.Join(dir, "x.txt"), dir} {
		if writeExport(bad, []byte("x")) == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "d.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if writeExport(filepath.Join(dir, "d.json"), []byte("x")) == nil {
		t.Fatal("replaced a directory")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Fatalf("left temporary files: %d", len(entries))
	}
}

func TestRestoreAllowedOnlyWhenDisconnected(t *testing.T) {
	for _, phase := range []trayPhase{trayStarting, trayOnline, trayStopping, trayUnverified} {
		if restoreAllowed(trayView{phase: phase}, false) != errLocked {
			t.Fatalf("phase %d allowed", phase)
		}
	}
	if restoreAllowed(trayView{}, true) != errLocked {
		t.Fatal("home session allowed")
	}
	if restoreAllowed(trayView{}, false) != nil || restoreAllowed(trayView{phase: trayFailed}, false) != nil {
		t.Fatal("disconnected refused")
	}
}

func TestRestoreDefaults(t *testing.T) {
	employee, _ := json.Marshal(scopedFixture())
	for _, seed := range []string{"", string(employee)} {
		dir := t.TempDir()
		keys := &windowsdesktop.MemoryKeys{}
		store, err := windowsdesktop.LoadOrCreate(dir, keys)
		if err != nil {
			t.Fatal(err)
		}
		custom, err := config.NewProfileLibrary(exportSecrets)
		if err != nil {
			t.Fatal(err)
		}
		if err = store.Save(custom); err != nil {
			t.Fatal(err)
		}
		c, err := projectLibrary(custom)
		if err != nil {
			t.Fatal(err)
		}
		libPath := filepath.Join(dir, windowsdesktop.LibraryFileName)
		sealed, _ := os.ReadFile(libPath)
		// A stale confirmation leaves everything as it was.
		stale := c
		stale.revision[0] ^= 1
		if _, _, err = stale.restoreDefaults(dir, keys, seed, time.Now()); err != errChanged {
			t.Fatalf("stale restore: %v", err)
		}
		if now, _ := os.ReadFile(libPath); !bytes.Equal(now, sealed) || countBackups(t, dir) != 0 {
			t.Fatal("stale restore wrote")
		}
		at := time.Date(2026, 12, 21, 9, 30, 0, 0, time.Local)
		restored, backup, err := c.restoreDefaults(dir, keys, seed, at)
		if err != nil {
			t.Fatal(err)
		}
		want, err := initialLibrary(seed)
		if err != nil {
			t.Fatal(err)
		}
		reloaded, err := windowsdesktop.Load(dir, keys)
		if err != nil {
			t.Fatal(err)
		}
		if text, _ := reloaded.Text(); text != want {
			t.Fatal("library is not the fresh-install seed")
		}
		fresh, _ := projectLibrary(want)
		if restored.revision != fresh.revision || len(restored.sources) != 1 {
			t.Fatal("catalog not refreshed")
		}
		if seed == "" && (len(restored.scenes) != 1 || len(restored.lines) != 1) {
			t.Fatalf("public default: %d scenes %d lines", len(restored.scenes), len(restored.lines))
		}
		if seed != "" && restored.selected().server != "private.example.invalid" {
			t.Fatal("employee preset not restored")
		}
		if filepath.Dir(backup) != dir || filepath.Base(backup) != restoreBackupPrefix+"20261221-093000.enc" {
			t.Fatalf("backup %q", backup)
		}
		if old, _ := os.ReadFile(backup); !bytes.Equal(old, sealed) {
			t.Fatal("backup is not the previous library")
		}
		// Windows reports synthetic Unix permission bits. The encrypted copy must still be a regular file.
		if info, err := os.Lstat(backup); err != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0) {
			t.Fatal("backup permissions")
		}
		// The backup opens with the same user key once renamed back.
		other := t.TempDir()
		if err = os.WriteFile(filepath.Join(other, windowsdesktop.LibraryFileName), sealed, 0o600); err != nil {
			t.Fatal(err)
		}
		back, err := windowsdesktop.Load(other, keys)
		if err != nil {
			t.Fatal(err)
		}
		if text, _ := back.Text(); text != custom {
			t.Fatal("backup does not reopen")
		}
		// A second restore in the same second keeps both backups.
		if _, second, err := restored.restoreDefaults(dir, keys, seed, at); err != nil || second == backup || countBackups(t, dir) != 2 {
			t.Fatalf("second restore %q %v", second, err)
		}
	}
}

func countBackups(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), restoreBackupPrefix) {
			n++
		}
	}
	return n
}

func TestRestoreNoticeNamesWhatIsKept(t *testing.T) {
	text := restoreNotice()
	for _, s := range []string{"本地来源和订阅来源", "场景", "线路组", "规则映射", "已保存的 VPN 账号", restoreBackupPrefix, "不会连接"} {
		if !strings.Contains(text, s) {
			t.Fatalf("notice lacks %s", s)
		}
	}
	if !strings.Contains(exportNotice("办公"), "密码、密钥和订阅地址将被移除") {
		t.Fatal("export notice")
	}
}
