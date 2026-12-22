package main

import (
	"fmt"
	"time"
)

// The panel mirrors one child. It never dials or retries on a timer.
type trayPhase uint8

const (
	trayIdle trayPhase = iota
	trayStarting
	trayOnline
	trayStopping
	trayFailed
	trayUnverified
)
const (
	exitCancelled = 20 + iota
	exitLost
	exitCleanup
	exitRoute
	exitPreflight
	exitOffline
	exitMoved
	exitRejected
)

type trayView struct {
	phase  trayPhase
	detail string
	since  time.Time
	// live marks a connected home session. Its worker compiled the plan
	// from one reviewed library revision before reporting ready, so later
	// saves cannot reach it and apply on the next connect.
	live bool
}

func (v trayView) canStart() bool { return v.phase == trayIdle || v.phase == trayFailed }

// canEdit follows the Mac policy: library editors save while connected and
// the running session keeps its plan. Starting and stopping stay locked,
// because the worker may still be reading the library.
func (v trayView) canEdit() bool { return v.canStart() || v.live && v.phase == trayOnline }
func (v *trayView) start() bool {
	if !v.canStart() {
		return false
	}
	*v = trayView{phase: trayStarting}
	return true
}
func (v *trayView) ready(now time.Time) {
	if v.phase == trayStarting {
		v.phase = trayOnline
		v.since = now
	}
}
func (v *trayView) stopping() {
	if v.phase == trayStarting || v.phase == trayOnline {
		v.phase = trayStopping
	}
}
func (v *trayView) finish(code uint32) {
	wasStopping := v.phase == trayStopping
	*v = trayView{phase: trayFailed, detail: "检查线路或登录信息"}
	switch code {
	case 0:
		if wasStopping {
			*v = trayView{detail: "已断开并清理"}
		} else {
			v.detail = "连接意外结束"
		}
	case exitCancelled:
		*v = trayView{detail: "已取消连接"}
	case exitLost:
		v.detail = "会话中断，已清理"
	case exitCleanup:
		v.phase = trayUnverified
		v.detail = "请检查网卡与路由"
	case exitRoute:
		v.detail = "目标路由不可用"
	case exitOffline:
		v.detail = "网络未恢复，手动重连"
	case exitMoved:
		v.detail = "出口已变化，手动重连"
	case exitPreflight:
		v.detail = "请检查网络和证书"
	case exitRejected:
		v.detail = "账号或证书未通过，请检查账号"
	}
}
func (v trayView) labels(now time.Time) (string, string) {
	switch v.phase {
	case trayStarting:
		return "连接中", "请完成授权与登录"
	case trayOnline:
		s := max(0, int(now.Sub(v.since).Seconds()))
		return "已连接", fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
	case trayStopping:
		return "断开中", "正在核对清理结果"
	case trayUnverified:
		return "清理待核实", v.detail
	case trayFailed:
		return "连接失败", v.detail
	default:
		if v.detail != "" {
			return "未连接", v.detail
		}
		return "未连接", "点按拨盘连接"
	}
}
