package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
)

var (
	errTrayInstance = errors.New("tray instance unavailable")
	errTrayBusy     = errors.New("tray is busy")
	errTrayElevated = errors.New("start the tray without elevation")
)

func shortcutLaunch(build string, argc int) bool { return build == "1" && argc == 1 }

// Keep different installation directories separate without publishing the path
// in the window class. Only a normal shortcut launch uses this class.
func shortcutClass(exe string) string {
	if exe == "" {
		return ""
	}
	return fmt.Sprintf("XDialWintunTray-Reopen-v1-%x", sha256.Sum256([]byte(strings.ToLower(exe))))
}

func trayLaunchHint(err error) string {
	switch {
	case errors.Is(err, errTrayElevated):
		return "请使用普通用户权限打开 XDial Wintun，无需以管理员身份运行。"
	case errors.Is(err, errTrayBusy):
		return "XDial Wintun 正在处理操作。请先完成已打开的菜单或对话框，或等待程序退出。"
	case errors.Is(err, errTrayInstance):
		return "无法打开已有的 XDial Wintun 面板。请在任务栏通知区（含隐藏图标）查看 XDial。若要切换版本，请先从原托盘菜单退出。"
	default:
		return "无法启动 XDial Wintun 托盘。请检查 Windows 任务栏是否正常，以及安装目录中的程序是否完整。"
	}
}
