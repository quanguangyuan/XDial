//go:build windows

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/windowsdesktop"
)

// Run the just-built CLI with a synthetic, user-protected library. No
// administrator permissions, network connection or driver are required.
func TestOfflineCLI(t *testing.T) {
	if os.Getenv("XDIAL_WINTUN_OFFLINE_TEST") != "1" {
		t.Skip("build the Windows CLI first")
	}
	exe, err := filepath.Abs(filepath.Join("..", "..", "build", "xdial-wintun.exe"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	store, err := windowsdesktop.LoadOrCreate(dir, windowsdesktop.DPAPIKeys{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	lib, err := config.NewProfileLibrary(`{"lines":[{"id":"lab","name":"Lab","type":"vpn","enabled":true,"vpn_server":"gateway.invalid"}],"scenarios":[{"id":"test","name":"Test","default_line_id":"lab"}],"active_scenario_id":"test"}`)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Save(lib); err != nil {
		t.Fatal(err)
	}
	snapshot := func() []byte {
		b, err := os.ReadFile(filepath.Join(dir, windowsdesktop.LibraryFileName))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	before := snapshot()
	for _, tc := range []struct {
		prefix, want string
		ok           bool
	}{
		{"10.253.255.241/32", "plan_ok (offline, no authentication or adapter)", true},
		{"0.0.0.0/0", "unsafe route or gateway", false},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		cmd := exec.CommandContext(ctx, exe, "-configuration", dir, "-route", tc.prefix)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		cancel()
		if (err == nil) != tc.ok || strings.TrimSpace(string(out)) != tc.want {
			t.Fatalf("offline CLI %s: %v, %q", tc.prefix, err, out)
		}
		if !bytes.Equal(before, snapshot()) {
			t.Fatal("offline check modified the encrypted library")
		}
	}
	t.Log("DPAPI library unchanged, offline plan accepted, default route rejected")
}
