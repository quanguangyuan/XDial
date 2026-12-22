package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func withLanguage(t *testing.T, l uiLang) {
	t.Helper()
	setUILanguage(l)
	t.Cleanup(func() { setUILanguage(langChinese) })
}

func TestEnglishTable(t *testing.T) {
	for zh, en := range enText {
		if !hasHan(zh) || strings.TrimSpace(zh) != zh {
			t.Fatalf("key %q", zh)
		}
		if en == "" || hasHan(en) || strings.TrimSpace(en) != en {
			t.Fatalf("%q => %q", zh, en)
		}
	}
}

func TestUITextLeavesChineseAndUserText(t *testing.T) {
	if uiText("已连接") != "已连接" || tr("中", "en") != "中" {
		t.Fatal("Chinese is the default")
	}
	withLanguage(t, langEnglish)
	for in, want := range map[string]string{
		"已连接":          "Connected",
		"设置…　F10":      "Settings…  F10",
		"线路管理　F3":      "Line Management  F3",
		"离线示例 · 退出后丢弃": "Offline sample · Discarded on exit",
		"   线路":        "   Lines",
		"自动连接已跳过：便携版不支持自动连接":  "Automatic connection skipped: The portable edition cannot connect automatically",
		"程序：C:\\XDial\\x.exe": "Program: C:\\XDial\\x.exe",
		"办公网络":                "办公网络", // a configuration name stays unchanged
		"办公网络 · 已停用":          "办公网络 · Disabled",
		"未知的句子。另一个":           "未知的句子。另一个",
		"Office":              "Office",
		"场景配置  ·  其他流量走直连":    "Scenario configuration  ·  其他流量走直连",
		"网址规则集会在连接前直接下载。已暂停。": "URL rule sets are downloaded directly before connecting. Paused.",
	} {
		if got := uiText(in); got != want {
			t.Fatalf("%q: %q", in, got)
		}
	}
	if tr("中", "en") != "en" {
		t.Fatal("tr")
	}
}

func TestCaptionRoundTrip(t *testing.T) {
	withLanguage(t, langEnglish)
	for zh, en := range enText {
		if got := uiText(chineseText(en)); got != en {
			t.Fatalf("%q -> %q -> %q", en, chineseText(en), got)
		}
		if chineseText(zh) != zh {
			t.Fatal(zh)
		}
	}
	setUILanguage(langChinese)
	if zh := uiText(chineseText("Lines")); zh != "线路" {
		t.Fatal(zh)
	}
}

func assertEnglish(t *testing.T, where string, labels ...string) {
	t.Helper()
	for _, s := range labels {
		if got := uiText(s); hasHan(got) {
			t.Errorf("%s: untranslated %q -> %q", where, s, got)
		}
	}
}

// The strings of the tray panel, its menus, connection states, the settings
// navigation and the 通用 pages all have English.
func TestMainSurfacesTranslated(t *testing.T) {
	withLanguage(t, langEnglish)
	for _, phase := range []trayPhase{trayIdle, trayStarting, trayOnline, trayStopping, trayFailed, trayUnverified} {
		title, hint := (trayView{phase: phase}).labels(time.Time{})
		if phase == trayOnline {
			hint = ""
		}
		assertEnglish(t, "phase", title, hint)
	}
	for _, code := range []uint32{0, exitCancelled, exitLost, exitCleanup, exitRoute, exitPreflight, exitOffline, exitMoved, exitRejected, 99} {
		for _, stopping := range []bool{false, true} {
			v := trayView{phase: trayOnline}
			if stopping {
				v.phase = trayStopping
			}
			v.finish(code)
			title, hint := v.labels(time.Time{})
			assertEnglish(t, "finish", title, hint)
		}
	}
	for _, home := range []bool{false, true} {
		for _, rules := range []bool{false, true} {
			for _, phase := range []trayPhase{trayIdle, trayOnline} {
				assertEnglish(t, "scene menu", sceneMenuLabel(home, trayView{phase: phase}, rules))
			}
		}
	}
	// Literal labels of the notification-area menus and panel in tray_windows.go,
	// home_panel_windows.go and home_recovery_windows.go.
	assertEnglish(t, "tray",
		"打开 XDial", "切换预览", "连接 VPN", "连接（单目标 VPN）", "按场景网段连接（直连阻断）", "断开", "取消连接",
		"停止自动重连", "设置…　F10", "连接诊断…　F11", "流量统计…", "当前场景详情", "刷新状态", "退出 XDial",
		"正在建立 VPN 隧道", "已连接 · 线路异常", "连接态预览", "未发起网络连接", "离线预览", "点按拨盘切换外观",
		"仅管理配置", "点按拨盘设置出口", "核对网络", "等待原出口恢复", "正在建立单目标隧道", "预检通过，请在本机登录",
		"正在检查线路与出口", "网段已启用", "点击设置账号", "账号已保存", "启动时自动连接", "正在恢复连接",
		"正在判断所在网络，稍后自动连接", "等待网络恢复", "自动重连已暂停，网络变化时会再试", "重连中",
		"账号或证书未通过，已停止自动重连", "无法自动恢复连接，请检查当前场景配置", "自动连接已跳过：便携版不支持自动连接",
		"已重新连接", "XDial 已恢复连接", "连接意外中断", "正在自动恢复连接", "线路异常", "网络已变化", "已切换到新的网络",
		"场景已切换", "手动选择", "自动 · 仅离线模拟", "自动 · 未设置匹配条件", "自动 · 已暂停", "重新开启自动以授权识别",
		"正在识别当前网络", "未能启动连接进程", "请检查场景网段规则", "请检查账号、网关和接入范围", "正在清理连接", "已断开")
	p := homePanel{}
	for _, packet := range []bool{false, true} {
		for _, internet := range []bool{false, true} {
			for _, routed := range []bool{false, true} {
				p.packet, p.internet, p.routed = packet, internet, routed
				assertEnglish(t, "reach", p.reach(trayOnline), p.reach(trayIdle))
			}
		}
	}
	c := catalog{
		lines:  []lineRow{{id: "direct", name: "直连", enabled: true}, {id: "vpn", name: "Office VPN", kind: "anyconnect", enabled: true}},
		scenes: []sceneRow{{id: "a", name: "Home", defaultID: "direct"}, {id: "b", name: "Work", defaultID: "vpn", bindings: 3}, {id: "c", name: "Other", defaultID: "missing"}},
		active: "a",
	}
	c.groups = []groupRow{{id: "g", members: []string{"vpn"}}}
	c.rules = []ruleRow{{id: "r", name: "Intranet", label: "Intranet", enabled: true, editable: true}, {id: "r2", name: "Mail", label: "Mail", enabled: true}, {id: "r3", name: "Docs", label: "Docs"}}
	c.mappings = map[string]mappingRow{"b": {bindings: []bindingRow{{rule: "r", line: "direct"}, {rule: "r2", line: "direct"}, {rule: "r3", line: "direct"}}}}
	for _, sc := range c.scenes {
		assertEnglish(t, "summary", c.homeSummary(sc))
	}
	h := p.height(c)
	s := surface{w: 360, h: h, scale: 1, pix: make([]uint32, 360*h)}
	live := homePanel{details: true, rules: true, health: lineHealth{names: []string{"Office VPN"}, retrying: true},
		lines:  []liveLine{{id: "direct", name: "直连", address: "查询中…", latency: "测速中…", retest: true}, {id: "vpn", name: "Office VPN", address: "未读到出口地址", latency: "失败", failing: true}},
		routes: c.panelRoutes(c.scenes[0], func(string) string { return "" })}
	h = live.height(c)
	s = surface{w: 360, h: h, scale: 1, pix: make([]uint32, 360*h)}
	for _, l := range s.homeView(live, c, trayView{phase: trayOnline}, "已连接 · 线路异常", "00:00:01", "", "Office VPN", "账号已保存", trafficMeter{}, time.Now()) {
		assertEnglish(t, "connected overview", l.label)
	}
	h = p.height(c)
	s = surface{w: 360, h: h, scale: 1, pix: make([]uint32, 360*h)}
	for _, l := range s.homeView(homePanel{details: true}, c, trayView{phase: trayOnline}, "已连接", "00:00:01", "", "Office VPN", "账号已保存", trafficMeter{}, time.Now()) {
		assertEnglish(t, "home", l.label)
	}
	for _, pg := range settingsPages {
		assertEnglish(t, "settings page", pg.title, pg.add, pg.more, searchHint(pg.title), emptyListLabel(pg.title, true), emptyListLabel(pg.title, false))
	}
	assertEnglish(t, "settings", "XDial 设置", "配置", "通用", "管理配置", "清除", "更多操作", "打开", "查看关联", "展开", "收起",
		"定位 VPN 线路", "查找场景", "全部线路", "按线路连接…", "按场景连接…", "仅本次连接…", "线路账号…", "检查网段…",
		"测速当前列表", "测速所选线路", "整组测速", "场景规则映射…", "Wi-Fi 自动切换…", "分流预览…", "无可用操作",
		"离线示例 · 退出后丢弃", "连接期间只读", latencyProgress(1, 2), "从文件导入…", "从链接订阅…", "选择配置", "添加配置", "新建空白配置…",
		"导出配置…", "恢复默认配置…", "重命名…", "从文件更新…", "立即更新", "正在更新…", "查看线路和规则…", "删除…", "配置库与连接…", "修改配置", "配置名称")
	for _, page := range []settingsPage{settingsLines, settingsGroups, settingsRules, settingsScenes} {
		for _, editable := range []bool{false, true} {
			for _, row := range c.settingsRows(page) {
				if sel, ok := c.settingsSelection(page, row, editable); ok {
					assertEnglish(t, "selection", sel.primary, sel.related, c.settingsQuick(page, row, editable).label)
				}
				if v, ok := c.compactRow(page, row, editable); ok {
					assertEnglish(t, "card", v.detail, v.state)
				}
			}
		}
	}
	for _, title := range generalTitles[1:] {
		assertEnglish(t, "general title", title)
	}
	states := []generalState{
		{managed: true, serviceReady: true, wifiRead: true, version: "v", edition: "公版"},
		{managed: true, wifiDenied: true, edition: "员工版"},
		{wifiChecking: true, prefs: startupPrefs{uiPrefs: uiPrefs{Appearance: "dark"}}},
		{prefs: startupPrefs{uiPrefs: uiPrefs{Appearance: "light"}}},
	}
	base, _ := feedBase(testFeed)
	rel, _ := parseUpdateManifest(base, testManifest(nil), "amd64")
	for stage := updateIdle; stage <= updateClosed; stage++ {
		for support := updateManual; support <= updateAvailable; support++ {
			states = append(states, generalState{updates: updateRow(updateState{stage: stage, release: rel}, support)})
		}
	}
	plain := rel
	plain.notes = "" // release notes come from the feed as written, like Android
	assertEnglish(t, "update", "发现新版本", "安装更新", "XDial 有新版本", "无法保存更新文件。", updateConfirm(plain))
	for _, st := range states {
		for page := generalStartup; page <= generalAbout; page++ {
			for _, r := range generalRows(page, st) {
				assertEnglish(t, "general row", r.name, r.detail, r.state)
			}
		}
	}
	assertEnglish(t, "choices", appearanceLabel("system"), appearanceLabel("light"), appearanceLabel("dark"), "仅 SOCKS5（Windows 版暂未提供）", "接管系统")
	for _, e := range []error{errLibrary, errChanged, errLocked, errLease, errPacketScene, errScenario, errSceneConnected,
		errSwitchExpired, errSwitchLogin, errSwitchUnavailable, errLineNotEditable, errExport, errSubscriptionURL,
		errLineFetch, errLineReferenced, errSourceUsed, errUpdate} {
		assertEnglish(t, "error", e.Error())
	}
}

// macPairs collects the Mac state.tr pairs and the String Catalog.
func macPairs(t *testing.T) map[string][]string {
	dir := filepath.Join("..", "..", "macos", "Sources", "XDial")
	files, err := filepath.Glob(filepath.Join(dir, "*.swift"))
	if err != nil || len(files) == 0 {
		t.Skip("Mac sources unavailable")
	}
	pairs := map[string][]string{}
	add := func(zh, en string) {
		if hasHan(en) || slices.Contains(pairs[zh], en) {
			return
		}
		pairs[zh] = append(pairs[zh], en)
	}
	unquote := func(s string) string { return strings.ReplaceAll(s, `\"`, `"`) }
	call := regexp.MustCompile(`\btr\(\s*"((?:[^"\\]|\\.)*)"\s*,\s*"((?:[^"\\]|\\.)*)"\s*\)`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range call.FindAllStringSubmatch(string(b), -1) {
			add(unquote(m[1]), unquote(m[2]))
		}
	}
	var catalog struct {
		Strings map[string]struct {
			Localizations map[string]struct {
				StringUnit struct{ Value string } `json:"stringUnit"`
			} `json:"localizations"`
		} `json:"strings"`
	}
	if b, err := os.ReadFile(filepath.Join(dir, "Localizable.xcstrings")); err == nil && json.Unmarshal(b, &catalog) == nil {
		for _, s := range catalog.Strings {
			zh, en := s.Localizations["zh-Hans"].StringUnit.Value, s.Localizations["en"].StringUnit.Value
			if zh != "" && en != "" {
				add(zh, en)
			}
		}
	}
	return pairs
}

// Where the Mac shows the same Chinese string, Windows uses its English.
func TestEnglishReusesMacWording(t *testing.T) {
	pairs := macPairs(t)
	shared := 0
	for zh, en := range enText {
		options := pairs[zh]
		if len(options) == 0 {
			continue
		}
		shared++
		if !slices.Contains(options, en) {
			t.Errorf("%q: Windows %q, Mac %q", zh, en, options)
		}
	}
	if shared < 40 {
		t.Fatalf("only %d shared strings; the Mac parser may be broken", shared)
	}
}
