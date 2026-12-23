package main

import "strconv"

// The four 通用 pages follow the Mac settings window: 启动与连接,
// 外观与语言, 系统与权限 and 关于与更新, in the same order and with the
// same wording. Options that only exist on Apple platforms (iCloud sync,
// beta channel, App Store notices) are left out. Options the Windows client
// does not provide yet stay visible but disabled, so the page reads the same.
type generalPage int

const (
	generalNone generalPage = iota
	generalStartup
	generalAppearance
	generalSystem
	generalAbout
)

var generalTitles = [...]string{"", "启动与连接", "外观与语言", "系统与权限", "关于与更新"}

type generalKey string

const (
	keyLogin         generalKey = "login"
	keyAutoConnect   generalKey = "auto-connect"
	keyNotifyDrop    generalKey = "notify-disconnect"
	keyNotifyScene   generalKey = "notify-scenario"
	keyNotifyNetwork generalKey = "notify-network"
	keyIngress       generalKey = "ingress"
	keySOCKSShare    generalKey = "socks-share"
	keySOCKSPort     generalKey = "socks-port"
	keyAppearance    generalKey = "appearance"
	keyLanguage      generalKey = "language"
	keyTraffic       generalKey = "traffic"
	keyComponents    generalKey = "components"
	keyInstall       generalKey = "install"
	keyLocation      generalKey = "location"
	keyUninstall     generalKey = "uninstall"
	keyVersion       generalKey = "version"
	keyUpdates       generalKey = "updates"
)

// Everything the pages show, gathered by the Windows host. No account,
// scenario or network secret is part of it.
type generalState struct {
	managed      bool // installed adapter service build
	serviceReady bool
	login        bool
	prefs        startupPrefs
	wifiDenied   bool
	wifiRead     bool // a Wi-Fi name has been read on this run
	wifiChecking bool
	version      string
	revision     string // seven hex digits, empty when unstamped

	updates generalRow // the 关于与更新 update row; zero means manual updates
	// The running home dial, for the SOCKS5 status line.
	connected      bool
	sessionSOCKS   int // the port the running session was reviewed with, 0 if none
	socksListening bool
	socksKnown     bool
}

// Launch and notification preferences live beside the protected library,
// never inside it. They hold no account, scenario or network data.
type startupPrefs struct {
	AutoConnect      bool `json:"auto_connect"`
	NotifyDisconnect bool `json:"notify_disconnect,omitempty"`
	NotifyScenario   bool `json:"notify_scenario,omitempty"`
	NotifyNetwork    bool `json:"notify_network,omitempty"`
	HideTraffic      bool `json:"hide_traffic,omitempty"` // the Mac default shows it
	uiPrefs
	// Local SOCKS5 sharing, off by default like the Mac. A zero or invalid
	// port means the Mac default 5181. Both apply on the next connection.
	SOCKSShare bool `json:"socks_share,omitempty"`
	SOCKSPort  int  `json:"socks_port,omitempty"`
}

type generalRow struct {
	key        generalKey
	progress   *int // nil outside an active download
	name       string
	detail     string // footnote or status under the name
	state      string // value shown at the right
	toggle, on bool
	disabled   bool // shown dimmed; the option is not available here
	act        bool // a click opens a menu, page or confirmation
	note       bool // a paragraph, not a control
}

func (r generalRow) summary() settingsSummary {
	return settingsSummary{
		progress: r.progress, name: r.name, detail: r.detail, state: r.state,
		active: r.on, canToggle: r.toggle,
		plain: true, dim: r.disabled, action: r.act && !r.disabled, note: r.note,
	}
}

func generalRows(page generalPage, st generalState) []generalRow {
	switch page {
	case generalStartup:
		portable := "安装 XDial 后可用，便携版每次连接都需要授权"
		login := generalRow{key: keyLogin, name: "登录时启动", toggle: true, on: st.login && st.managed, disabled: !st.managed}
		auto := generalRow{key: keyAutoConnect, name: "启动时自动连接", toggle: true, on: st.prefs.AutoConnect && st.managed, disabled: !st.managed,
			detail: "下次启动时连接上次使用的场景。修改此选项不会立即连接。"}
		if !st.managed {
			login.detail, auto.detail = portable, portable
		}
		drop := generalRow{key: keyNotifyDrop, name: "意外断线与重连时通知", toggle: true, on: st.prefs.NotifyDisconnect}
		scene := generalRow{key: keyNotifyScene, name: "场景切换时通知", toggle: true, on: st.prefs.NotifyScenario}
		network := generalRow{key: keyNotifyNetwork, name: "网络变化时通知", toggle: true, on: st.prefs.NotifyNetwork}
		recovery := "意外断线后会尝试恢复连接；手动断开后不会自动恢复。"
		if !st.managed {
			recovery = "意外断线后不会自动恢复：便携版每次连接都需要授权。安装 XDial 后可自动恢复。"
		}
		return []generalRow{
			login, auto, drop, scene, network,
			{key: keyIngress, name: "连接方式", state: "接管系统", detail: "系统流量按当前场景分流。", act: true},
			{key: keySOCKSShare, name: "同时开放本机 SOCKS5", toggle: true, on: st.prefs.SOCKSShare, detail: socksShareStatus(st)},
			{key: keySOCKSPort, name: "SOCKS5 端口", state: strconv.Itoa(st.prefs.socksPort()), act: true, detail: "端口只接受本机连接，无需认证，支持 TCP 与 UDP。"},
			{note: true, name: "本机 SOCKS5 的开关和端口在下次连接时生效，当前连接保持原设置。"},
			{note: true, name: recovery},
		}
	case generalAppearance:
		traffic := generalRow{key: keyTraffic, name: "在任务栏显示网速", toggle: true, on: !st.prefs.HideTraffic,
			detail: "连接后在任务栏图标的提示中显示经过 XDial 的下载和上传速率。"}
		return []generalRow{
			{key: keyAppearance, name: "外观", state: appearanceLabel(st.prefs.Appearance), act: true},
			{key: keyLanguage, name: "语言", state: currentUILanguage().displayName(), act: true, detail: "配置名称和个人输入保持原样。"},
			traffic,
		}
	case generalSystem:
		comp := generalRow{key: keyComponents, name: "系统组件", state: "未就绪"}
		switch {
		case st.managed && st.serviceReady:
			comp.state, comp.detail = "已就绪", "网卡服务与 Wintun 网卡已就绪"
		case st.managed:
			comp.detail = "网卡服务未运行，可以先编辑配置。请在「安装与维护」中检查。"
		default:
			comp.state, comp.detail = "便携版", "未安装网卡服务，每次连接都需要管理员授权。"
		}
		loc := generalRow{key: keyLocation, name: "Wi-Fi 名称读取"}
		switch {
		case st.wifiDenied:
			loc.state, loc.detail, loc.act = "设置…", "未开启，手动连接仍可用。请在 Windows 定位设置中允许应用访问位置。", true
		case st.wifiRead:
			loc.state, loc.detail = "已允许", "已允许，可按 Wi-Fi 自动选择场景。"
		case st.wifiChecking:
			loc.state, loc.detail = "", "正在检查权限"
		default:
			loc.state, loc.detail, loc.act = "设置…", "暂时无法读取，手动连接仍可用。", true
		}
		return []generalRow{
			comp,
			{key: keyInstall, name: "安装与维护…", detail: "查看网卡服务、安装位置和当前版本", act: true},
			loc,
			{note: true, name: "配置和账号凭据使用 Windows 数据保护加密保存，仅当前 Windows 用户可以读取。"},
			{key: keyUninstall, name: "卸载…", detail: "在 Windows「已安装的应用」中卸载 XDial", act: true},
		}
	case generalAbout:
		detail := tr("Windows · 测试版", "Windows · Beta")
		if st.revision != "" {
			detail += " · " + st.revision
		}
		up := st.updates
		if up.key == "" {
			up = updateRow(updateState{}, updateManual)
		}
		return []generalRow{{key: keyVersion, name: "XDial", state: st.version, detail: detail}, up}
	}
	return nil
}
