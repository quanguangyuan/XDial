//go:build windows

package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/windowsdesktop"
	"golang.org/x/sys/windows"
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
		extra        []string
	}{
		{"10.253.255.241/32", "plan_ok (offline, no authentication or adapter)", true, nil},
		{"0.0.0.0/0", "unsafe route or gateway", false, nil},
		{"10.253.255.241/32", "tray requires a local absolute configuration directory, private /32 and uplink only", false, []string{"-tray", "-connect", "-uplink", "8"}},
		{"10.253.255.240/30", "tray requires one private IPv4 /32", false, []string{"-tray", "-uplink", "8"}},
		{"10.253.255.241/32", "connection cancelled", false, []string{"-tray-worker", "invalid", "-uplink", "8"}},
		{"10.253.255.241/32", fmt.Sprintf("plan_ok credentials_present=false elevated=%t", windows.GetCurrentProcessToken().IsElevated()), true, []string{"-readiness"}},
		{"10.253.255.241/32", "saved credentials unavailable", false, []string{"-connect", "-verify-once"}},
		{"10.253.255.240/30", "verification requires one /32", false, []string{"-connect", "-verify-once"}},
		{"10.253.255.241/32", "invalid verification mode", false, []string{"-verify-once"}},
		{"10.253.255.241/32", "invalid uplink or prompt mode", false, []string{"-prompt"}},
		{"10.253.255.241/32", "invalid uplink or prompt mode", false, []string{"-probe-uplink", "-uplink", "8", "-connect"}},
		{"10.253.255.241/32", "invalid uplink or prompt mode", false, []string{"-connect", "-verify-once", "-prompt"}},
		{"10.253.255.241/32", "interactive console required", false, []string{"-connect", "-verify-once", "-prompt", "-uplink", "8"}},
		{"10.253.255.241/32", "invalid verification mode", false, []string{"-connect", "-readiness"}},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		args := append([]string{"-configuration", dir, "-route", tc.prefix}, tc.extra...)
		cmd := exec.CommandContext(ctx, exe, args...)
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
	// The synthetic saved fields must never appear in the readiness output.
	saved, err := config.NewProfileLibrary(`{"lines":[{"id":"lab","name":"Lab","type":"vpn","enabled":true,"vpn_server":"gateway.invalid","vpn_username":"fixture-user","vpn_password":"fixture-password"}],"scenarios":[{"id":"test","name":"Test","default_line_id":"lab"}],"active_scenario_id":"test"}`)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Save(saved); err != nil {
		t.Fatal(err)
	}
	before = snapshot()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-configuration", dir, "-route", "10.253.255.241/32", "-readiness")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != fmt.Sprintf("plan_ok credentials_present=true elevated=%t", windows.GetCurrentProcessToken().IsElevated()) || !bytes.Equal(before, snapshot()) {
		t.Fatal("saved credential readiness mismatch or library changed")
	}
	cmd = exec.CommandContext(ctx, exe, "-configuration", dir, "-route", "10.253.255.241/32", "-connect", "-verify-once", "-prompt", "-uplink", "8")
	cmd.Dir = dir
	out, err = cmd.CombinedOutput()
	if err == nil || strings.TrimSpace(string(out)) != "interactive console required" || !bytes.Equal(before, snapshot()) {
		t.Fatal("interactive mode accepted redirected input or modified storage")
	}
	t.Log("interactive verification refused redirected input even with saved fields")
	t.Log("saved synthetic fields detected without disclosure")
	t.Log("DPAPI library unchanged, offline plan accepted, default route rejected, unattended mode stopped before DNS without credentials")
}

// No connect, DNS or traffic. Check socket selection for both transports.
func TestUplinkSocket(t *testing.T) {
	ifaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, nic := range ifaces {
		src, e := uplinkSource(&nic)
		if e != nil {
			continue
		}
		for _, kind := range []int{syscall.SOCK_STREAM, syscall.SOCK_DGRAM} {
			h, e := syscall.Socket(syscall.AF_INET, kind, 0)
			if e != nil {
				t.Fatal(e)
			}
			defer syscall.Closesocket(h)
			if bindUplink(&nic, netip.Addr{})(int(h)) == nil {
				t.Fatal("changed source accepted")
			}
			if e = bindUplink(&nic, src)(int(h)); e != nil {
				t.Fatal(e)
			}
		}
		t.Log("verified IPv4 uplink readback on TCP and UDP sockets")
		return
	}
	t.Fatal("no unambiguous IPv4 uplink available")
}
