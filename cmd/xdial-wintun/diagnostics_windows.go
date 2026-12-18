package main

import (
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

func (s *traySession) observe(d *diagnostics, now time.Time) {
	type signal struct {
		handle windows.Handle
		event  observation
	}
	items := []signal{{s.verified, uplinkVerified}, {s.starting, startingTunnel}, {s.ready, routeReady}, {s.checking, pathChecking}, {s.restored, pathRestored}, {s.cleaned, cleanupVerified}}
	if d.home {
		// In a home session checking means routed and restored means ended.
		items = []signal{{s.verified, uplinkVerified}, {s.starting, startingTunnel}, {s.ready, routeReady}, {s.cleaned, cleanupVerified}}
	}
	for _, item := range items {
		if item.handle == 0 || d.seen(item.event) {
			continue
		}
		if r, err := windows.WaitForSingleObject(item.handle, 0); err == nil && r == windows.WAIT_OBJECT_0 {
			d.record(item.event, now)
		}
	}
}
func showDiagnostics() {
	if tray.menu || formDraft != nil {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	snapshot, now := tray.diagnostic, time.Now()
	if snapshot.n == 0 {
		message("连接诊断", snapshot.report(now), 0x40)
		return
	}
	if !message("连接诊断 · 本次快照", snapshot.report(now)+"\n\n是否将这份脱敏快照导出为本地文本？", 0x124) {
		return
	}
	fields := []formField{{Label: "本地目录的完整路径"}}
	if !editForm(tray.hwnd, "导出诊断", "只导出上方快照。新建文件，不覆盖已有记录。", fields) {
		return
	}
	dir := filepath.Clean(strings.TrimSpace(fields[0].Value))
	if !filepath.IsAbs(dir) || strings.HasPrefix(dir, "\\") || windows.GetDriveType(wide(filepath.VolumeName(dir)+"\\")) != windows.DRIVE_FIXED {
		message("未导出", "请选择已有的本地固定磁盘目录。", 0x30)
		return
	}
	path, err := snapshot.export(dir, now)
	if err != nil {
		showError(err)
		return
	}
	message("诊断已导出", path, 0x40)
}
