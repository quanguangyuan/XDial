package main

import (
	"slices"
	"testing"
)

func generalNames(rows []generalRow) []string {
	var names []string
	for _, r := range rows {
		if !r.note {
			names = append(names, r.name)
		}
	}
	return names
}

// The pages keep the Mac order and wording; Apple-only options are absent.
func TestGeneralPagesFollowMac(t *testing.T) {
	st := generalState{managed: true, serviceReady: true, version: "v", edition: "员工版"}
	want := map[generalPage][]string{
		generalStartup:    {"登录时启动", "启动时自动连接", "意外断线与重连时通知", "场景切换时通知", "网络变化时通知", "连接方式", "同时开放本机 SOCKS5", "SOCKS5 端口"},
		generalAppearance: {"外观", "语言", "在任务栏显示网速"},
		generalSystem:     {"系统组件", "安装与维护…", "Wi-Fi 名称读取", "卸载…"},
		generalAbout:      {"XDial", "手动更新"},
	}
	for page, names := range want {
		if got := generalNames(generalRows(page, st)); !slices.Equal(got, names) {
			t.Fatalf("page %d: %q", page, got)
		}
	}
	rows := generalRows(generalStartup, st)
	if last := rows[len(rows)-1]; !last.note || last.name != "意外断线后会尝试恢复连接；手动断开后不会自动恢复。" {
		t.Fatal("recovery note", last)
	}
	if rows[1].detail != "下次启动时连接上次使用的场景。修改此选项不会立即连接。" {
		t.Fatal("auto-connect footnote")
	}
	for _, r := range rows {
		if (r.key == keySOCKSShare || r.key == keySOCKSPort) && r.disabled {
			t.Fatal("local SOCKS5 sharing is available on Windows")
		}
		if r.key == keySOCKSPort && (r.state != "5181" || !r.act) {
			t.Fatal("SOCKS5 port row", r)
		}
	}
	if generalRows(generalNone, st) != nil {
		t.Fatal("no page")
	}
}

func TestGeneralToggleState(t *testing.T) {
	st := generalState{managed: true, login: true, prefs: startupPrefs{AutoConnect: true, NotifyScenario: true, HideTraffic: true}}
	on := map[generalKey]bool{}
	for _, p := range []generalPage{generalStartup, generalAppearance} {
		for _, r := range generalRows(p, st) {
			if r.toggle {
				on[r.key] = r.on
			}
		}
	}
	if !on[keyLogin] || !on[keyAutoConnect] || on[keyNotifyDrop] || !on[keyNotifyScene] || on[keyNotifyNetwork] || on[keyTraffic] {
		t.Fatal(on)
	}
	// A portable copy can neither register at sign-in nor dial unattended.
	st.managed = false
	for _, r := range generalRows(generalStartup, st)[:2] {
		if !r.disabled || r.on || r.detail != "仅网卡服务版支持，便携版每次连接都需要授权" {
			t.Fatal("portable", r)
		}
	}
	if v := (generalRow{toggle: true, on: true, disabled: true}).summary(); !v.canToggle || !v.active || !v.dim || v.action || !v.plain {
		t.Fatal(v)
	}
}

func TestGeneralLocationRow(t *testing.T) {
	find := func(st generalState) generalRow {
		for _, r := range generalRows(generalSystem, st) {
			if r.key == keyLocation {
				return r
			}
		}
		t.Fatal("missing")
		return generalRow{}
	}
	if r := find(generalState{wifiDenied: true}); !r.act || r.state != "设置…" {
		t.Fatal("denied", r)
	}
	if r := find(generalState{wifiRead: true}); r.act || r.state != "已允许" {
		t.Fatal("granted", r)
	}
	if r := find(generalState{wifiChecking: true}); r.act || r.detail != "正在检查权限" {
		t.Fatal("checking", r)
	}
}
