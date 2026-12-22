package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kafeifei/xdial/core/libbox"
	"github.com/kafeifei/xdial/core/windowsdesktop"
)

// 导出配置 and 恢复默认配置 follow the Mac profile management actions.
// Export writes one source as the same redacted Profile document the Mac
// writes. Restore replaces the whole library with what a fresh install of
// this edition gets and keeps the old encrypted file beside it.

const restoreBackupPrefix = "profiles-before-restore-"

var errExport = errors.New("无法导出此配置，原文件未改动")

// exportSource returns the document for one source in the library and a
// suggested file name. Like the Mac, global groups and scenes are not part
// of a source. Libbox removes passwords, keys, UUIDs and source URLs and
// marks the document as requiring input, so it imports on the Mac. Libbox
// keeps a VPN line's vpn_username; Windows import refuses VPN login fields
// and keeps accounts outside the library, so it is cleared here as well.
func exportSource(lib, id string) ([]byte, string, error) {
	var doc struct {
		Profiles []struct {
			ID      string          `json:"id"`
			Name    string          `json:"name"`
			Profile json.RawMessage `json:"profile"`
		} `json:"profiles"`
	}
	if id == "" || json.Unmarshal([]byte(lib), &doc) != nil {
		return nil, "", errExport
	}
	for _, p := range doc.Profiles {
		if p.ID != id || len(p.Profile) == 0 {
			continue
		}
		data, err := libbox.ExportProfile(string(p.Profile))
		if err != nil || data == "" {
			return nil, "", errExport
		}
		var value any
		if json.Unmarshal([]byte(data), &value) != nil {
			return nil, "", errExport
		}
		clearUsernames(value)
		out, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return nil, "", errExport
		}
		return out, exportFileName(p.Name), nil
	}
	return nil, "", errExport
}

func clearUsernames(value any) {
	switch value := value.(type) {
	case map[string]any:
		for key, child := range value {
			if _, ok := child.(string); ok && strings.Contains(strings.ToLower(key), "username") {
				value[key] = ""
				continue
			}
			clearUsernames(child)
		}
	case []any:
		for _, child := range value {
			clearUsernames(child)
		}
	}
}

// exportFileName mirrors the Mac default "<配置名称>.json" with characters
// Windows does not accept in a file name replaced.
func exportFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, safeLabel(name))
	name = strings.TrimRight(name, ". ")
	if r := []rune(name); len(r) > 80 {
		name = string(r[:80])
	}
	if name == "" {
		name = "XDial 配置"
	}
	return name + ".json"
}

// writeExport replaces path with data in one rename, like the Mac atomic
// write. The destination is a user-chosen regular file, never a directory
// or link.
func writeExport(path string, data []byte) error {
	path = filepath.Clean(path)
	if len(data) == 0 || !filepath.IsAbs(path) || strings.IndexByte(path, 0) >= 0 || !strings.EqualFold(filepath.Ext(path), ".json") {
		return errors.New("请选择本机 JSON 文件位置")
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("请选择本机 JSON 文件位置")
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".xdial-export-*")
	if err != nil {
		return errors.New("无法写入所选位置")
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if syncErr := f.Sync(); err == nil {
		err = syncErr
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil || os.Rename(f.Name(), path) != nil {
		return errors.New("无法写入所选位置")
	}
	return nil
}

func exportNotice(name string) string {
	return fmt.Sprintf("导出「%s」的线路和规则。全局线路组和场景不包含在内；密码、密钥和订阅地址将被移除，使用前需要重新填写。\n\n继续选择保存位置？", safeLabel(name))
}

// restoreAllowed follows the Mac rule: only while fully disconnected. A home
// session or a pending automatic reconnect counts as connected.
func restoreAllowed(view trayView, session bool) error {
	if !view.canStart() || session {
		return errLocked
	}
	return nil
}

func restoreNotice() string {
	target := "全新安装时的默认配置（仅含直连和默认场景）"
	if employeeProfile != "" {
		target = "随包预置的员工版配置"
	}
	return "这会用" + target + "替换配置库：\n" +
		"· 移除所有本地来源和订阅来源，以及其中的线路和规则\n" +
		"· 移除全部场景、线路组、规则映射、Wi-Fi 与地区对应和自动选择设置\n\n" +
		"保留：\n" +
		"· 已保存的 VPN 账号。账号按线路和服务器单独加密保存在配置库之外；恢复后线路不同时需要重新填写\n" +
		"· 原配置库备份为同目录下的 " + restoreBackupPrefix + "….enc\n" +
		"· 通用设置\n\n" +
		"不会连接，也不会改动系统网络。确认恢复默认配置？"
}

// restoreDefaults replaces the library in dir with the seed a fresh install
// of this edition writes. c is the catalog the user confirmed; a library
// changed since then is not replaced. The previous sealed file is kept next
// to the library under the same user key. Saved accounts are not touched.
func (c catalog) restoreDefaults(dir string, keys windowsdesktop.KeyStore, seed string, now time.Time) (catalog, string, error) {
	path := filepath.Join(dir, windowsdesktop.LibraryFileName)
	before, err := readLibraryFile(path)
	if err != nil {
		return c, "", errLibrary
	}
	store, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		return c, "", errLibrary
	}
	text, err := store.Text()
	if err != nil {
		return c, "", errLibrary
	}
	if sha256.Sum256([]byte(text)) != c.revision {
		return c, "", errChanged
	}
	// The store keeps no handle to its sealed bytes. Reading the file on both
	// sides of Load ties the backup to the library that was decrypted; a later
	// writer is caught by the store's own conflict check on Save.
	after, err := readLibraryFile(path)
	if err != nil || !bytes.Equal(before, after) {
		return c, "", errChanged
	}
	fresh, err := initialLibrary(seed)
	if err != nil {
		return c, "", errLibrary
	}
	restored, err := projectLibrary(fresh)
	if err != nil {
		return c, "", errLibrary
	}
	backup, err := writeRestoreBackup(dir, before, now)
	if err != nil {
		return c, "", errors.New("无法备份原配置库，未恢复默认配置")
	}
	if err = store.Save(fresh); err != nil {
		os.Remove(backup)
		if errors.Is(err, windowsdesktop.ErrConflict) {
			return c, "", errChanged
		}
		return c, "", errors.New("恢复失败，原配置未替换")
	}
	return restored, backup, nil
}

func readLibraryFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 64<<20 {
		return nil, errLibrary
	}
	return os.ReadFile(path)
}

func writeRestoreBackup(dir string, sealed []byte, now time.Time) (string, error) {
	stamp := now.Format("20060102-150405")
	for i := 1; i <= 20; i++ {
		name := restoreBackupPrefix + stamp
		if i > 1 {
			name += fmt.Sprintf("-%d", i)
		}
		path := filepath.Join(dir, name+".enc")
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(sealed)
		if syncErr := f.Sync(); err == nil {
			err = syncErr
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(path)
			return "", err
		}
		return path, nil
	}
	return "", os.ErrExist
}
