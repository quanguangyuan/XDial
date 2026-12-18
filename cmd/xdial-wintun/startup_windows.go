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

// Launch preferences live beside the protected library, never inside it.
// They hold no account, scenario or network data.
type startupPrefs struct {
	AutoConnect bool `json:"auto_connect"`
}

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

func loadStartup() startupPrefs {
	var p startupPrefs
	path, e := startupPath()
	if e != nil {
		return p
	}
	b, e := os.ReadFile(path)
	if e != nil || len(b) > 4096 || json.Unmarshal(b, &p) != nil {
		return startupPrefs{}
	}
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
	return os.Rename(f.Name(), path)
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

func startupMenu() {
	if tray.menu || formDraft != nil || tray.quitting || previewOnly() {
		return
	}
	managed := installedHome()
	prefs := loadStartup()
	login := loginEnabled()
	note := "仅网卡服务版支持，便携版每次连接都需要授权"
	if managed {
		note = "启动与连接"
	}
	items := []menuItem{
		{title: note, disabled: true},
		{title: "登录 Windows 时启动 XDial", checked: login, disabled: !managed},
		{title: "启动时自动连接上次的场景", checked: prefs.AutoConnect, disabled: !managed},
		{title: "意外断线后自动恢复（手动断开不恢复）", checked: managed, disabled: true},
	}
	switch pick(items) {
	case 1:
		if setLoginEnabled(!login) != nil {
			showError(errors.New("无法修改当前用户的启动项。"))
		}
	case 2:
		prefs.AutoConnect = !prefs.AutoConnect
		if saveStartup(prefs) != nil {
			showError(errChanged)
			return
		}
		if prefs.AutoConnect {
			message("启动时自动连接", "下次打开 XDial 时，用已保存的账号连接上次使用的场景。修改此选项不会立即连接。", 0x40)
		}
	}
}
