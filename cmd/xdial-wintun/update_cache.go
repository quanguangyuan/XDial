package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The previous tray cannot run deferred cleanup when setup stops it. The
// newly installed tray removes the used package and the helper copy instead.
// A newer installer may still be waiting for the user's approval.
func spentUpdate(name string, build int, age time.Duration) bool {
	for _, pattern := range [][2]string{{"restart-", ".exe"}, {"download-", ".part"}} {
		id, ok := strings.CutPrefix(name, pattern[0])
		if !ok {
			continue
		}
		id, ok = strings.CutSuffix(id, pattern[1])
		if !ok {
			return false
		}
		n, err := strconv.ParseUint(id, 10, 32)
		return err == nil && strconv.FormatUint(n, 10) == id && (pattern[0] == "restart-" || age >= 24*time.Hour)
	}
	v, ok := strings.CutPrefix(name, "XDial-Windows-Employee-")
	if !ok {
		return false
	}
	v, ok = strings.CutSuffix(v, "-Setup.exe")
	if !ok || !dottedVersion(v) {
		return false
	}
	n, _ := strconv.Atoi(v[strings.LastIndexByte(v, '.')+1:])
	return n <= build
}

// Inspect only regular files in this edition's cache. A helper finishing
// its handoff may still be locked by Windows, so report whether to retry.
func cleanUpdateCache(root string, build int) bool {
	dir := filepath.Join(root, "updates")
	for _, p := range []string{filepath.Dir(root), root, dir} {
		info, err := os.Lstat(p)
		if err != nil || !plainDir(info) {
			return false
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	retry := false
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || reparsePoint(info) || !spentUpdate(entry.Name(), build, time.Since(info.ModTime())) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil && !os.IsNotExist(err) {
			retry = true
		}
	}
	return retry
}
