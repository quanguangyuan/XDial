package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// Set when Windows starts the tray from the per-user Run entry.
var loginLaunch bool

func startupPath() (string, error) {
	dir, e := editionDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(dir, "startup.json"), nil
}

// The tray tooltip reads these every second while connected.
var startupCache *startupPrefs

func loadStartup() startupPrefs {
	if startupCache != nil {
		return *startupCache
	}
	var p startupPrefs
	path, e := startupPath()
	if e != nil {
		return p
	}
	b, e := os.ReadFile(path)
	if e != nil || len(b) > 4096 || json.Unmarshal(b, &p) != nil {
		p = startupPrefs{}
	}
	startupCache = &p
	return p
}

func saveStartup(p startupPrefs) error {
	path, e := startupPath()
	if e != nil {
		return e
	}
	b, _ := json.Marshal(p)
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0700) != nil {
		return errChanged
	}
	f, e := os.CreateTemp(dir, ".startup-*")
	if e != nil {
		return errChanged
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if closeErr := f.Close(); e != nil || closeErr != nil {
		return errChanged
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	startupCache = &p
	return nil
}

// Only the installed service build has a stable, protected image path.
// A portable copy can move or be deleted, so it never registers itself.
func loginCommand() (string, error) {
	if !installedHome() {
		return "", errors.ErrUnsupported
	}
	exe, e := os.Executable()
	if e != nil {
		return "", e
	}
	return windows.ComposeCommandLine([]string{exe, "-login"}), nil
}

func loginEnabled() bool {
	want, e := loginCommand()
	if e != nil {
		return false
	}
	k, e := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if e != nil {
		return false
	}
	defer k.Close()
	v, _, e := k.GetStringValue(brokerName())
	return e == nil && strings.EqualFold(v, want)
}

func setLoginEnabled(on bool) error {
	k, _, e := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if e != nil {
		return e
	}
	defer k.Close()
	if !on {
		if e = k.DeleteValue(brokerName()); errors.Is(e, registry.ErrNotExist) {
			return nil
		}
		return e
	}
	cmd, e := loginCommand()
	if e != nil {
		return e
	}
	return k.SetStringValue(brokerName(), cmd)
}

// Older or moved installs can leave a Run entry that names another image.
// Remove only our own value name when it no longer matches this build.
func repairLoginEntry() {
	if !installedHome() {
		return
	}
	k, e := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if e != nil {
		return
	}
	defer k.Close()
	v, _, e := k.GetStringValue(brokerName())
	if e != nil {
		return
	}
	if want, err := loginCommand(); err == nil && !strings.EqualFold(v, want) {
		k.SetStringValue(brokerName(), want)
	}
}
