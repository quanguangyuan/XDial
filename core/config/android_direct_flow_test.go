package config

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise route.final through the real runtime. The loopback ingress supplies
// the stale IP and the request supplies the only trustworthy name.
func TestAndroidIPv4OnlyDirectFallbackConnectsBySniffedHost(t *testing.T) {
	binary, err := exec.LookPath("sing-box")
	if err != nil {
		t.Skip("sing-box not installed")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, r.Host) }))
	defer server.Close()
	dir := t.TempDir()
	p := &Profile{Scenarios: []Scenario{{ID: "s", DefaultLineID: "direct"}}, ActiveScenarioID: "s"}
	raw, err := GenerateSingBoxAndroidWithDirectIPv4Only(p, dir, []string{"192.0.2.53"}, true)
	if err != nil {
		t.Fatal(err)
	}
	var cfg SingBoxConfig
	if err = json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().(*net.TCPAddr)
	listener.Close()
	cfg.Inbounds = []map[string]interface{}{{"type": "direct", "listen": "127.0.0.1", "listen_port": address.Port, "network": "tcp", "override_address": "2001:db8::10", "override_port": server.Listener.Addr().(*net.TCPAddr).Port}}
	cfg.DNS["servers"] = []map[string]interface{}{{"type": "hosts", "tag": mobilePublicDNSTag, "predefined": map[string]string{"app.example": "127.0.0.1"}}}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "live.json")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "run", "-c", path)
	var logs strings.Builder
	cmd.Stdout = &logs
	cmd.Stderr = &logs
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		cmd.Wait()
		if t.Failed() {
			t.Log(logs.String())
		}
	}()
	var conn net.Conn
	for ctx.Err() == nil {
		conn, err = net.DialTimeout("tcp", address.String(), 100*time.Millisecond)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: app.example\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	response, err := io.ReadAll(conn)
	if err != nil || !strings.HasSuffix(string(response), "app.example") {
		t.Fatalf("fallback response %q, error %v", response, err)
	}
}
