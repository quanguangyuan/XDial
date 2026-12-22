package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const testFeed = "https://updates.example/xdial/windows/"

func testManifest(change func(m map[string]any)) []byte {
	m := map[string]any{
		"schema_version": 1, "channel": "employee", "product": "xdial-windows-employee", "arch": "amd64", "engine": "wintun",
		"version": "0.1.0", "build": 1200, "revision": strings.Repeat("ab", 20),
		"size": 31499435, "sha256": strings.Repeat("0f", 32),
		"url":   "https://updates.example/xdial/downloads/XDial-Windows-" + strings.Repeat("0f", 32) + ".exe",
		"notes": "Windows 员工版 0.1.0 (1200)\n\n• 设置可检查更新",
	}
	if change != nil {
		change(m)
	}
	b, _ := json.Marshal(m)
	return b
}

func TestFeedBase(t *testing.T) {
	if _, ok := feedBase(testFeed); !ok {
		t.Fatal("rejected the employee feed")
	}
	for _, bad := range []string{"", "http://a.example/x/", "https://a.example/x", "https://u:p@a.example/x/",
		"https://a.example/x/?q=1", "https://a.example/x/#f", "https:///x/", "https://a.example/a/../b/"} {
		if _, ok := feedBase(bad); ok {
			t.Error("accepted", bad)
		}
	}
}

func TestParseUpdateManifest(t *testing.T) {
	base, _ := feedBase(testFeed)
	r, err := parseUpdateManifest(base, testManifest(nil), "amd64")
	if err != nil || r.version.label() != "0.1.0 (1200)" || r.size != 31499435 || !strings.HasPrefix(r.notes, "Windows 员工版") {
		t.Fatal(r, err)
	}
	if r.engine != "wintun" || r.fileName() != "XDial-Windows-Employee-0.1.0.1200-Setup.exe" {
		t.Fatal(r.fileName())
	}
	if !r.newerThan(appVersion{"0.1.0", 1199}) || r.newerThan(appVersion{"0.1.0", 1200}) || r.newerThan(appVersion{"9.0.0", 1201}) {
		t.Fatal("ordering is by build number only")
	}
	for name, change := range map[string]func(map[string]any){
		"schema":        func(m map[string]any) { m["schema_version"] = 2 },
		"channel":       func(m map[string]any) { m["channel"] = "public" },
		"product":       func(m map[string]any) { m["product"] = "xdial-wintun-service" },
		"engine":        func(m map[string]any) { m["engine"] = "tun" },
		"no engine":     func(m map[string]any) { delete(m, "engine") },
		"arch":          func(m map[string]any) { m["arch"] = "arm64" },
		"version":       func(m map[string]any) { m["version"] = "0.1" },
		"build":         func(m map[string]any) { m["build"] = 0 },
		"big build":     func(m map[string]any) { m["build"] = 70000 },
		"revision":      func(m map[string]any) { m["revision"] = "abc" },
		"sha":           func(m map[string]any) { m["sha256"] = strings.Repeat("0F", 32) },
		"size":          func(m map[string]any) { m["size"] = 0 },
		"huge":          func(m map[string]any) { m["size"] = maxUpdateSize + 1 },
		"other host":    func(m map[string]any) { m["url"] = "https://evil.example/XDial.exe" },
		"http":          func(m map[string]any) { m["url"] = "http://updates.example/x.exe" },
		"not exe":       func(m map[string]any) { m["url"] = "https://updates.example/x.zip" },
		"query":         func(m map[string]any) { m["url"] = "https://updates.example/x.exe?a=1" },
		"credentials":   func(m map[string]any) { m["url"] = "https://a@updates.example/x.exe" },
		"control notes": func(m map[string]any) { m["notes"] = "a\u202eb" },
		"long notes":    func(m map[string]any) { m["notes"] = strings.Repeat("新", maxUpdateNotes+1) },
	} {
		if _, err := parseUpdateManifest(base, testManifest(change), "amd64"); err == nil {
			t.Error("accepted", name)
		}
	}
	if _, err := parseUpdateManifest(base, []byte("<html>"), "amd64"); err == nil {
		t.Error("accepted HTML")
	}
	if _, err := parseUpdateManifest(base, make([]byte, maxUpdateManifest+1), "amd64"); err == nil {
		t.Error("accepted an oversize manifest")
	}
}

func TestUpdateRow(t *testing.T) {
	base, _ := feedBase(testFeed)
	rel, _ := parseUpdateManifest(base, testManifest(nil), "amd64")
	at := time.Date(2026, 12, 22, 15, 4, 0, 0, time.Local)
	for _, c := range []struct {
		st      updateState
		support updateSupport
		name    string
		act     bool
		detail  string
	}{
		{updateState{}, updateManual, "手动更新", false, "测试版不接收自动更新"},
		{updateState{}, updatePortable, "检查更新", false, "便携版不自动更新"},
		{updateState{}, updateAvailable, "检查更新", true, "每 12 小时"},
		{updateState{stage: updateChecking}, updateAvailable, "正在检查更新…", false, ""},
		{updateState{stage: updateLatest, checked: at}, updateAvailable, "检查更新", true, "已经是最新版本 · 检查于 15:04"},
		{updateState{stage: updateFound, release: rel}, updateAvailable, "下载更新…", true, "新版本 0.1.0 (1200) 可用"},
		{updateState{stage: updateFetching, release: rel, percent: 42}, updateAvailable, "正在下载更新…", false, ""},
		{updateState{stage: updateReady, release: rel}, updateAvailable, "安装更新…", true, "已下载并验证签名"},
		{updateState{stage: updateFailed}, updateAvailable, "检查更新", true, "暂时无法检查更新"},
		{updateState{stage: updateClosed}, updateAvailable, "检查更新", true, "更新渠道暂未开放"},
		{updateState{stage: updateFound, release: rel}, updateUnsigned, "需要手动安装", false, "当前版本未签名"},
	} {
		r := updateRow(c.st, c.support)
		if r.key != keyUpdates || r.name != c.name || (r.act && !r.disabled) != c.act || !strings.Contains(r.detail, c.detail) {
			t.Errorf("%v/%v: %+v", c.st.stage, c.support, r)
		}
	}
	if r := updateRow(updateState{stage: updateFetching, percent: 42}, updateAvailable); r.state != "42%" {
		t.Fatal(r.state)
	}
	if !strings.Contains(updateConfirm(rel), "设置可检查更新") || !strings.Contains(updateConfirm(rel), "管理员确认") {
		t.Fatal(updateConfirm(rel))
	}
}

func TestAboutRows(t *testing.T) {
	rows := generalRows(generalAbout, generalState{version: "0.1.0 (1187)", revision: "e596db7", edition: "员工版"})
	if len(rows) != 2 || rows[0].state != "0.1.0 (1187)" || !strings.HasSuffix(rows[0].detail, " · e596db7") || rows[1].name != "手动更新" {
		t.Fatal(rows)
	}
	rows = generalRows(generalAbout, generalState{updates: updateRow(updateState{}, updateAvailable)})
	if rows[1].name != "检查更新" || !rows[1].act {
		t.Fatal(rows[1])
	}
}

func TestDialogAccepted(t *testing.T) {
	// IDOK, IDCANCEL, IDABORT, IDRETRY, IDIGNORE, IDYES, IDNO, failure.
	for r, want := range map[uintptr]bool{1: true, 2: false, 3: false, 4: false, 5: false, 6: true, 7: false, 0: false} {
		if dialogAccepted(r) != want {
			t.Fatalf("dialogAccepted(%d) = %v", r, !want)
		}
	}
}
