package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSpentUpdate(t *testing.T) {
	for name, want := range map[string]bool{
		"restart-1234567890.exe": true, "restart-.exe": false, "restart-abc.exe": false, "restart-9.exe.bak": false,
		"download-12.part": false, "download-abc.part": false, "config.json": false,
		"XDial-Windows-Employee-0.1.0.1195-Setup.exe": true, "XDial-Windows-Employee-0.1.0.1194-Setup.exe": true,
		"XDial-Windows-Employee-0.1.0.1196-Setup.exe": false, "XDial-Windows-Employee-0.1.0.01195-Setup.exe": false,
		"XDial-Windows-Public-0.1.0.1195-Setup.exe": false,
	} {
		if spentUpdate(name, 1195, 0) != want {
			t.Error(name)
		}
	}
	if !spentUpdate("download-123.part", 1195, 25*time.Hour) {
		t.Fatal("stale download")
	}
}
func TestCleanUpdateCache(t *testing.T) {
	root := filepath.Join(t.TempDir(), "employee")
	dir := filepath.Join(root, "updates")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"restart-31.exe", "XDial-Windows-Employee-0.1.0.1195-Setup.exe", "download-23.part", "other.exe"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("a"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "restart-26.exe"), 0700); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if cleanUpdateCache(root, 1195) {
			t.Fatal("unexpected retry")
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 3 || entries[0].Name() != "download-23.part" || entries[1].Name() != "other.exe" || entries[2].Name() != "restart-26.exe" {
		t.Fatal(entries, err)
	}
}
func TestUpdateCacheSkipsLinkedDirectory(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	file := filepath.Join(outside, "restart-42.exe")
	if err := os.WriteFile(file, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "updates")); err != nil {
		t.Skip(err)
	}
	cleanUpdateCache(root, 1195)
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
}
