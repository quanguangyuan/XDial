package main

// Display only. The single-host dial retains its own phase and diagnostics.
type systemNotice uint8

const (
	noticeNone systemNotice = iota
	noticeWaiting
	noticeConnecting
	noticeOnline
	noticeFailed
	noticeEnded
	noticeStopping
	noticeCleanup
	noticeUnknown
)

func (n systemNotice) title(scoped bool) string {
	switch n {
	case noticeWaiting:
		return "系统 VPN 等待登录"
	case noticeConnecting:
		return "系统 VPN 正在连接"
	case noticeOnline:
		if scoped {
			return "系统 VPN 已连接 · 场景网段"
		}
		return "系统 VPN 已连接 · 网关范围"
	case noticeFailed:
		return "系统 VPN 未接入"
	case noticeEnded:
		return "系统 VPN 已断开"
	case noticeStopping:
		return "系统 VPN 正在停止"
	case noticeCleanup:
		return "系统 VPN 清理未确认"
	default:
		return "系统 VPN 状态未知"
	}
}

func (n systemNotice) detail() (string, string, string) {
	switch n {
	case noticeWaiting:
		return "请在系统 VPN 窗口登录", "登录前请核对网关。关闭任一窗口均会断开。", "停止"
	case noticeConnecting:
		return "正在登录并建立隧道", "等待系统 VPN 确认接入。关闭窗口可取消。", "停止"
	case noticeOnline:
		return "内网转发已启用", "在系统 VPN 窗口查看接入范围和实时状态。用完请点“停止”。", "停止"
	case noticeFailed:
		return "本次连接未建立", "请返回系统 VPN 窗口查看原因。不会自动重试。", "关闭"
	case noticeEnded:
		return "内网转发已停止", "请返回系统 VPN 窗口查看断开原因。不会自动重连。", "关闭"
	case noticeStopping:
		return "正在结束本次会话", "正在等待系统 VPN 退出…", "停止"
	case noticeCleanup:
		return "未收到清理确认", "请检查系统网络状态。", "关闭"
	default:
		return "无法读取连接状态", "请在系统 VPN 窗口查看详情。", "停止"
	}
}

const (
	systemMenuReturn = 2
	systemMenuStop   = 3
)

func (n systemNotice) menuItems(scoped bool) []menuItem {
	var stop string
	switch n {
	case noticeWaiting, noticeConnecting:
		stop = "取消连接"
	case noticeOnline:
		stop = "断开系统 VPN"
	case noticeFailed, noticeEnded:
		stop = "关闭本次会话"
	case noticeUnknown:
		stop = "停止本次会话"
	default:
		return nil
	}
	return []menuItem{
		{title: n.title(scoped), disabled: true}, {},
		systemMenuReturn: {title: "返回系统 VPN"},
		systemMenuStop:   {title: stop},
	}
}
