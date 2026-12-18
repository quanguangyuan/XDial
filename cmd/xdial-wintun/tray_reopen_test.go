package main

import (
	"errors"
	"strings"
	"testing"
)

func TestTrayShortcutIsolation(t *testing.T) {
	if !shortcutLaunch("1", 1) || shortcutLaunch("", 1) || shortcutLaunch("1", 2) || shortcutLaunch("1", 4) {
		t.Fatal("only the no-argument GUI may reopen a panel or show launch errors")
	}
	const path = "C:/Some Directory/版本一/tray.exe"
	class := shortcutClass(path)
	if class == "" || strings.Contains(class, "版本一") || shortcutClass("") != "" || class != shortcutClass(strings.ToUpper(path)) || class == shortcutClass("C:/Some Directory/版本二/tray.exe") {
		t.Fatal("shortcut class did not isolate the installation")
	}
}

func TestTrayShortcutFeedback(t *testing.T) {
	for err, want := range map[error]string{errTrayBusy: "对话框", errTrayInstance: "通知区", errTrayElevated: "普通用户", errors.New("private path"): "安装目录"} {
		got := trayLaunchHint(err)
		if !strings.Contains(got, want) || strings.Contains(got, err.Error()) {
			t.Fatalf("unexpected startup hint %q", got)
		}
	}
}
