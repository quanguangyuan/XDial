//go:build windows

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBrokerUpdateFrameRoundTrip(t *testing.T) {
	req := brokerUpdateRequest{
		Path: `C:\Users\User\AppData\Local\XDial-Wintun\employee\updates\XDial-Windows-Employee-0.1.0.1194-Setup.exe`,
		Args: []string{"0.1.0", "1194", strings.Repeat("a", 40), "1234", strings.Repeat("b", 64), "213.1"},
	}
	frame, err := brokerUpdateFrame(req)
	if err != nil {
		t.Fatal(err)
	}
	got, marked := parseBrokerUpdateFrame(frame)
	if !marked || !reflect.DeepEqual(got, req) {
		t.Fatalf("round trip mismatch: marked=%v got=%#v want=%#v", marked, got, req)
	}
	if _, marked = parseBrokerUpdateFrame([]byte("not an update")); marked {
		t.Fatal("accepted a non-update frame")
	}
	if got, marked = parseBrokerUpdateFrame([]byte(brokerUpdatePrefix + "{")); !marked || got.Path != "" {
		t.Fatalf("malformed update frame was not rejected: marked=%v got=%#v", marked, got)
	}
}

func TestValidateBrokerUpdateRequest(t *testing.T) {
	root := t.TempDir()
	current := appVersion{name: "0.1.0", build: 1193}
	revision := strings.Repeat("a", 40)
	hash := strings.Repeat("b", 64)
	args := []string{"0.1.0", "1194", revision, "1", hash}
	path := filepath.Join(root, "XDial-Windows-Employee-0.1.0.1194-Setup.exe")
	if err := os.WriteFile(path, []byte{0}, 0o600); err != nil {
		t.Fatal(err)
	}
	if rel, err := validateBrokerUpdateRequest(brokerUpdateRequest{Path: path, Args: args}, current, root); err != nil || rel.version.build != 1194 {
		t.Fatalf("valid request rejected: rel=%#v err=%v", rel, err)
	}
	for name, req := range map[string]brokerUpdateRequest{
		"outside root":    {Path: filepath.Join(filepath.Dir(root), filepath.Base(path)), Args: args},
		"wrong file name": {Path: filepath.Join(root, "other.exe"), Args: args},
		"same version":    {Path: path, Args: []string{"0.1.0", "1193", revision, "1", hash}},
		"traversal":       {Path: root + `\..\elsewhere\` + filepath.Base(path), Args: args},
	} {
		if _, err := validateBrokerUpdateRequest(req, current, root); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
