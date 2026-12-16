package main

import (
	"strings"
	"testing"
)

func TestSystemNoticeLabels(t *testing.T) {
	for _, tc := range []struct {
		n              systemNotice
		status, action string
	}{
		{noticeWaiting, "等待登录", "停止"}, {noticeConnecting, "正在连接", "停止"},
		{noticeOnline, "已连接", "停止"}, {noticeFailed, "未接入", "关闭"},
		{noticeEnded, "已断开", "关闭"}, {noticeStopping, "正在停止", "停止"},
		{noticeCleanup, "清理未确认", "关闭"}, {noticeUnknown, "状态未知", "停止"},
	} {
		info, hint, action := tc.n.detail()
		if action != tc.action || info == "" || hint == "" {
			t.Fatal("missing parent detail", tc.n)
		}
		for _, scoped := range []bool{false, true} {
			title := tc.n.title(scoped)
			if !strings.Contains(title, tc.status) || strings.Contains(title, "已连接") != (tc.n == noticeOnline) || strings.Contains(title, "场景网段") != (tc.n == noticeOnline && scoped) || strings.Contains(title, "网关范围") != (tc.n == noticeOnline && !scoped) {
				t.Fatal("wrong system VPN status", title)
			}
		}
	}
}

func TestSystemTrayMenuCommands(t *testing.T) {
	for n, label := range map[systemNotice]string{
		noticeWaiting: "取消连接", noticeConnecting: "取消连接", noticeOnline: "断开系统 VPN",
		noticeFailed: "关闭本次会话", noticeEnded: "关闭本次会话", noticeUnknown: "停止本次会话",
	} {
		for _, scoped := range []bool{false, true} {
			items := n.menuItems(scoped)
			if len(items) != 4 || !items[0].disabled || items[0].title != n.title(scoped) || items[1].title != "" || items[systemMenuReturn] != (menuItem{title: "返回系统 VPN"}) || items[systemMenuStop] != (menuItem{title: label}) {
				t.Fatal("wrong system menu", n, items)
			}
		}
	}
	for _, n := range []systemNotice{noticeNone, noticeStopping, noticeCleanup, 255} {
		if len(n.menuItems(false)) != 0 {
			t.Fatal("unexpected commands", n)
		}
	}
}
