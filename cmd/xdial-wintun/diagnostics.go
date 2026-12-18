package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// A single attempt, bounded by the event vocabulary. There are no free-form
// fields for names, endpoints, paths, errors, credentials or profile data.
type observation uint8

const (
	requestLaunch observation = iota
	workerStarted
	uplinkVerified
	startingTunnel
	routeReady
	pathChecking
	pathRestored
	stopRequested
	cleanupVerified
	workerEnded
	observations
)

var observationLabels = [observations]string{"请求启动", "工作进程启动", "出口与 TLS 预检通过", "开始建立连接", "会话及目标路由就绪", "正在核对原网络", "原网络复核通过，保留会话", "已请求停止", "临时网卡和目标路由撤销通过", "本轮结束"}

type diagnostics struct {
	at    [observations]time.Time
	order [observations]observation
	n     int
	code  uint32
	// The home dial is a system connection with scene routing, not the
	// single-target mode, and does not use the path check events.
	home bool
}

func (d *diagnostics) record(event observation, now time.Time) {
	if event >= observations || now.IsZero() || d.seen(event) || d.seen(workerEnded) {
		return
	}
	d.order[d.n] = event
	d.n++
	d.at[event] = now
}
func (d *diagnostics) seen(event observation) bool { return !d.at[event].IsZero() }
func (d *diagnostics) finish(code uint32, now time.Time) uint32 {
	if d.seen(workerEnded) {
		return d.code
	}
	// An exit status alone cannot prove withdrawal. In particular an unexpected
	// worker exit must not unlock a second connection after starting the adapter.
	if d.seen(workerStarted) && !d.seen(cleanupVerified) && (d.seen(startingTunnel) || d.seen(routeReady) || code == 0 || code == exitLost || code == exitOffline || code == exitMoved) {
		code = exitCleanup
	}
	switch code {
	case 0, 1, exitCancelled, exitLost, exitRoute, exitPreflight, exitOffline, exitMoved, exitCleanup:
	default:
		code = exitCleanup
	}
	d.code = code
	d.record(workerEnded, now)
	return code
}
func (d *diagnostics) result() string {
	if d.n == 0 {
		return "暂无连接记录"
	}
	if !d.seen(workerEnded) {
		return "尚未结束"
	}
	switch d.code {
	case 0:
		if d.seen(stopRequested) {
			return "正常断开"
		}
		return "工作进程意外结束"
	case exitCancelled:
		if !d.seen(workerStarted) {
			return "启动已取消"
		}
		return "连接已取消"
	case exitLost:
		return "会话中断"
	case exitRoute:
		return "目标路由不可用"
	case exitOffline:
		return "原网络未在时限内恢复，请手动重连"
	case exitMoved:
		return "出口已变化，请手动重连"
	case exitPreflight:
		return "出口或证书预检未通过"
	case exitCleanup:
		return "清理未确认，暂停连接"
	default:
		if !d.seen(workerStarted) {
			return "工作进程未启动"
		}
		if d.seen(startingTunnel) {
			return "认证或隧道启动失败，原因未细分"
		}
		if d.seen(uplinkVerified) {
			return "预检后未进入建链阶段"
		}
		return "准备或预检阶段失败，原因未细分"
	}
}
func (d diagnostics) report(now time.Time) string {
	if d.n == 0 {
		return diagnosticVersion() + "\r\n暂无真实连接记录。示例模式不生成连接记录。"
	}
	var b strings.Builder
	kind := "单目标连接诊断"
	if d.home {
		kind = "主页连接诊断"
	}
	fmt.Fprintf(&b, "%s\r\n%s\r\n结果　%s\r\n", diagnosticVersion(), kind, d.result())
	if d.seen(routeReady) {
		end := now
		if d.seen(workerEnded) {
			end = d.at[workerEnded]
		}
		fmt.Fprintf(&b, "就绪后观察时长　%d 秒\r\n", max(0, int(end.Sub(d.at[routeReady]).Seconds())))
	}
	switch {
	case d.seen(cleanupVerified):
		if d.home {
			b.WriteString("本地撤销　临时网卡、路由和 DNS 已验证\r\n")
		} else {
			b.WriteString("本地撤销　已验证\r\n")
		}
	case d.seen(startingTunnel) || d.seen(routeReady) || d.seen(workerEnded) && d.code == exitCleanup:
		b.WriteString("本地撤销　未确认\r\n")
	default:
		b.WriteString("未观察到隧道启动\r\n")
	}
	b.WriteString("\r\n托盘观察时间（相对本轮开始）\r\n")
	for _, e := range d.order[:d.n] {
		fmt.Fprintf(&b, "+%.1f 秒　%s\r\n", d.at[e].Sub(d.at[d.order[0]]).Seconds(), observationLabels[e])
	}
	b.WriteString("\r\n未核验远端注销或业务可达性。")
	return b.String()
}
func (d diagnostics) export(dir string, now time.Time) (string, error) {
	failed := errors.New("无法写入诊断文件，请检查本地目录")
	if d.n == 0 {
		return "", errors.New("暂无可导出的连接记录")
	}
	f, err := os.CreateTemp(dir, "XDial-diagnostics-*.txt")
	if err != nil {
		return "", failed
	}
	_, writeErr := f.WriteString("\ufeff" + d.report(now))
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		os.Remove(f.Name())
		return "", failed
	}
	return f.Name(), nil
}

// A failed home worker reports rejection separately; every other failure
// after start is a lost session unless the worker named a known exit.
func homeDiagnosticCode(code uint32) uint32 {
	switch code {
	case exitRoute, exitPreflight, exitOffline, exitMoved, exitCleanup:
		return code
	case exitRejected:
		return 1
	}
	return exitLost
}
