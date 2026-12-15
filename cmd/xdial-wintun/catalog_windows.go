package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/windowsdesktop"
)

func loadStore(dir string) (*windowsdesktop.Store, error) {
	return windowsdesktop.Load(dir, windowsdesktop.DPAPIKeys{Dir: dir})
}
func catalogFor(dir string) (catalog, error) {
	store, e := loadStore(dir)
	if e != nil {
		return catalog{}, errLibrary
	}
	lib, e := store.Text()
	if e != nil {
		return catalog{}, errLibrary
	}
	return projectLibrary(lib)
}
func message(title, body string, flags uintptr) bool {
	r, _, _ := user32.NewProc("MessageBoxW").Call(tray.hwnd, uintptr(unsafe.Pointer(wide(body))), uintptr(unsafe.Pointer(wide(title))), flags)
	return r == 6
}
func showError(e error) { message("XDial", e.Error(), 0x30) }
func (c catalog) description() string {
	sc := c.scene(c.active)
	vpn := c.selected()
	name := vpn.name
	if !vpn.usable() {
		name = "无可用 VPN"
	}
	return fmt.Sprintf("当前场景　%s\n%s\n本次单目标线路　%s\n\n仅接管指定的单个 IPv4 地址。完整规则集与 DNS 策略尚未启用。", sc.name, c.summary(sc), name)
}
func reloadCatalog() {
	if previewOnly() || !tray.canStart() {
		return
	}
	c, e := catalogFor(tray.options.dir)
	if e != nil {
		tray.catalog = catalog{}
		showError(e)
	} else {
		tray.catalog = c
	}
	refreshTray()
}
func applyChange(change catalogEdit) error {
	if !tray.canStart() {
		return errLocked
	}
	if previewOnly() {
		next, e := editLibrary(tray.sample, change)
		if e != nil {
			return e
		}
		c, e := projectLibrary(next)
		if e != nil {
			return e
		}
		if c.revision != tray.catalog.revision {
			tray.latencyDemo = latencyJobs{}
		}
		tray.sample, tray.catalog = next, c
	} else {
		s, e := loadStore(tray.options.dir)
		if e != nil {
			return errLibrary
		}
		c, e := tray.catalog.commit(s, change, tray.trayView)
		if e != nil {
			return e
		}
		tray.catalog = c
	}
	if !tray.catalog.automatic {
		resetWifi()
	}
	tray.trayView = trayView{}
	refreshTray()
	return nil
}
func changeOnce(change catalogEdit) {
	if e := applyChange(change); e != nil {
		showError(e)
		if errors.Is(e, errChanged) {
			reloadCatalog()
		}
	}
}

// Each native menu holds its own list of choices. A menu selection refers to
// that snapshot, never the ordinal in a later library revision.
type menuItem struct {
	title             string
	checked, disabled bool
}

func createTrayMenu(items []menuItem) uintptr {
	m, _, _ := user32.NewProc("CreatePopupMenu").Call()
	if m == 0 {
		return 0
	}
	for i, item := range items {
		var flags uintptr
		if item.checked {
			flags |= 8
		}
		if item.disabled {
			flags |= 3
		}
		if item.title == "" {
			flags |= 0x800
		}
		caption := wide(strings.ReplaceAll(item.title, "&", "&&"))
		if ok, _, _ := user32.NewProc("AppendMenuW").Call(m, flags, uintptr(i+1), uintptr(unsafe.Pointer(caption))); ok == 0 {
			user32.NewProc("DestroyMenu").Call(m)
			return 0
		}
	}
	return m
}

func pick(items []menuItem) int {
	m := createTrayMenu(items)
	if m == 0 {
		return -1
	}
	defer user32.NewProc("DestroyMenu").Call(m)
	var pt point
	user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	if !visible() {
		showTray()
	}
	user32.NewProc("SetForegroundWindow").Call(tray.hwnd)
	id, _, _ := user32.NewProc("TrackPopupMenu").Call(m, 0x182, uintptr(pt.X), uintptr(pt.Y), 0, tray.hwnd, 0)
	if id == 0 || id > uintptr(len(items)) || items[id-1].disabled || items[id-1].title == "" {
		return -1
	}
	return int(id) - 1
}
func catalogMenu(lines bool) {
	if tray.menu {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false; refreshTray() }()
	if tray.phase == trayOnline && tray.options.rules {
		message("当前网段策略", tray.catalog.description()+"\n\n本次使用场景网段顺序，仅接管指定地址。直连将被阻断。请先断开再切换场景。", 0x40)
		return
	}
	if !lines && tray.phase == trayOnline {
		onlineSceneMenu()
		return
	}
	if !tray.canStart() {
		message("当前连接", tray.catalog.description()+"\n\n断开后可编辑配置。已连接时可用 F2 比较场景。", 0x40)
		return
	}
	c := tray.catalog
	if lines {
		var items []menuItem
		for i, l := range c.lines {
			items = append(items, menuItem{title: fmt.Sprintf("%d. %s · %d 处引用", i+1, l.label(), l.refs), checked: l.id == c.selected().id})
		}
		items = append(items, menuItem{}, menuItem{title: "新增 VPN 线路…", disabled: c.remoteEditor}, menuItem{title: "全部线路测速范围（仅预览）…"})
		i := pick(items)
		if i < 0 {
			return
		}
		if i == len(c.lines)+1 {
			showVPNForm(lineRow{})
			return
		}
		if i == len(c.lines)+2 {
			rows := make([]memberChoice, 0, len(c.lines))
			for _, l := range c.lines {
				rows = append(rows, memberChoice{id: l.id})
			}
			showLatencyScope("全部线路", c.latencyScope(rows))
			return
		}
		l := c.lines[i]
		if l.kind != "vpn" || l.remote {
			message("线路信息", fmt.Sprintf("引用次数　%d\n\n%s", l.refs, c.latencyExit(l.id).description()), 0x40)
			return
		}
		action := pick([]menuItem{{title: "编辑 VPN 线路…"}, {title: "删除线路…", disabled: l.refs > 0 || l.protected}, {title: "单条出口预览…"}})
		if action == 2 {
			message("单条出口预览", c.latencyExit(l.id).description(), 0x40)
		} else if action == 0 {
			showVPNForm(l)
		} else if action == 1 && message("删除线路", "确定删除未使用的线路“"+l.name+"”？", 0x134) {
			changeOnce(catalogEdit{op: "removeVPN", id: l.id})
		}
		return
	}
	var items []menuItem
	for i, sc := range c.scenes {
		items = append(items, menuItem{title: fmt.Sprintf("%d. %s　%s", i+1, sc.name, c.summary(sc)), checked: sc.id == c.active})
	}
	items = append(items, menuItem{}, menuItem{title: "新建场景…"}, menuItem{title: "编辑当前场景…", disabled: c.active == ""}, menuItem{title: "删除其他场景…", disabled: len(c.scenes) < 2})
	i := pick(items)
	if i < 0 {
		return
	}
	if i < len(c.scenes) {
		if id := c.scenes[i].id; id != c.active || c.automatic {
			changeOnce(catalogEdit{op: "select", id: id})
		}
		return
	}
	switch i - len(c.scenes) {
	case 1:
		showSceneForm(sceneRow{})
	case 2:
		showSceneForm(c.scene(c.active))
	case 3:
		i = pick(items[:len(c.scenes)])
		if i < 0 {
			return
		}
		sc := c.scenes[i]
		if sc.id == c.active {
			showError(errors.New("不能删除当前场景"))
			return
		}
		if message("删除场景", "确定删除场景“"+sc.name+"”及其中的绑定？线路将保留。", 0x134) {
			changeOnce(catalogEdit{op: "removeScene", id: sc.id})
		}
	}
}
func showVPNForm(l lineRow) {
	title := "编辑 VPN 线路"
	hint := "仅支持主机名或 IPv4，可附端口。每次登录手动输入账号。"
	disabled := 0
	if l.id == "" {
		title = "新增 VPN 线路 · " + tray.catalog.editor
	} else if !l.enabled {
		disabled = 1
	}
	if l.protected {
		hint = "线路已有账号，服务器地址只读。要更换地址，请新增线路。"
	}
	fields := []formField{{Label: "线路名称", Value: l.name}, {Label: "服务器", Value: l.server, ReadOnly: l.protected}, {Label: "状态", Choices: []string{"启用", "停用"}, Selected: disabled}}
	for editForm(tray.hwnd, title, hint, fields) {
		if fields[2].Selected < 0 {
			return
		}
		e := applyChange(catalogEdit{op: "vpn", id: l.id, name: fields[0].Value, server: fields[1].Value, enabled: fields[2].Selected == 0})
		if e == nil {
			return
		}
		showError(e)
		if errors.Is(e, errChanged) {
			reloadCatalog()
			return
		}
	}
}
func showSceneForm(sc sceneRow) {
	title := "编辑当前场景"
	if sc.id == "" {
		title = "新建并选择场景"
	}
	var choices, ids []string
	selected := -1
	for _, l := range tray.catalog.lines {
		if (!l.enabled || l.emptyGroup) && l.id != sc.defaultID {
			continue
		}
		if l.id == sc.defaultID || sc.id == "" && l.id == tray.catalog.selected().id {
			selected = len(ids)
		}
		ids = append(ids, l.id)
		choices = append(choices, fmt.Sprintf("%d. %s", len(ids), l.label()))
	}
	if len(ids) == 0 {
		return
	}
	if selected < 0 && sc.id == "" {
		selected = 0
	}
	fields := []formField{{Label: "场景名称", Value: sc.name}, {Label: "默认线路", Choices: choices, Selected: selected}}
	for editForm(tray.hwnd, title, "保留已有规则绑定。单目标模式优先使用绑定中的 VPN，直连场景可保存但不能拨号。", fields) {
		j := fields[1].Selected
		if j < 0 || j >= len(ids) {
			showError(errors.New("请选择默认线路"))
			continue
		}
		e := applyChange(catalogEdit{op: "scene", id: sc.id, name: fields[0].Value, lineID: ids[j]})
		if e == nil {
			return
		}
		showError(e)
		if errors.Is(e, errChanged) {
			reloadCatalog()
			return
		}
	}
}
func setupTray() {
	if tray.menu || !tray.canStart() || tray.previewLocked {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	nics, e := net.Interfaces()
	if e != nil {
		showError(errors.New("无法枚举网络接口"))
		return
	}
	choices := []string{"仅管理配置，不连接"}
	ids := []uint{0}
	selected := 0
	for _, n := range nics {
		if n.Flags&net.FlagLoopback != 0 {
			continue
		}
		if _, err := uplinkSource(&n); err != nil {
			continue
		}
		ids = append(ids, uint(n.Index))
		choices = append(choices, fmt.Sprintf("%s · 接口 %d", safeLabel(n.Name), n.Index))
		if uint(n.Index) == tray.options.uplink {
			selected = len(ids) - 1
		}
	}
	addr := ""
	if tray.options.target.IsValid() {
		addr = tray.options.target.Addr().String()
	}
	fields := []formField{{Label: "本机加密配置库目录", Value: tray.options.dir}, {Label: "授权的单个内网 IPv4 地址（仅管理时留空）", Value: addr}, {Label: "VPN 连接出口", Choices: choices, Selected: selected}}
	for editForm(tray.hwnd, "打开配置库", "地址和出口可留空。编辑会保存到所选库。不要接管网关、DNS 或远控地址。", fields) {
		dir := filepath.Clean(strings.TrimSpace(fields[0].Value))
		j := fields[2].Selected
		if j < 0 || j >= len(ids) || !filepath.IsAbs(dir) || strings.HasPrefix(dir, "\\") {
			showError(errors.New("请选择本机绝对路径和连接方式"))
			continue
		}
		var target netip.Prefix
		if j > 0 || strings.TrimSpace(fields[1].Value) != "" {
			ip, e := netip.ParseAddr(strings.TrimSpace(fields[1].Value))
			if e != nil || !ip.Is4() || !ip.IsPrivate() || j == 0 {
				showError(errors.New("请同时填写私网 IPv4 和出口，或将两项留空"))
				continue
			}
			target = netip.PrefixFrom(ip, 32)
		}
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			showError(errLibrary)
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, windowsdesktop.LibraryFileName)); errors.Is(err, os.ErrNotExist) {
			if !message("新建本地配置库", "此目录没有配置库。是否在此创建受当前用户保护的空白配置库？", 0x134) {
				continue
			}
			if _, err := windowsdesktop.LoadOrCreate(dir, windowsdesktop.DPAPIKeys{Dir: dir}); err != nil {
				showError(errLibrary)
				continue
			}
		}
		c, err := catalogFor(dir)
		if err != nil {
			showError(err)
			continue
		}
		tray.catalog = c
		tray.options = trayOptions{dir, target, ids[j], false}
		resetWifi()
		tray.sample = ""
		tray.latencyDemo = latencyJobs{}
		tray.trayView = trayView{}
		refreshTray()
		return
	}
}

func importLocal() {
	if previewOnly() || !tray.canStart() || tray.menu {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	fields := []formField{{Label: "来源名称"}, {Label: "本机 JSON 配置文件的完整路径"}}
	if !editForm(tray.hwnd, "导入本地配置", "先预览，确认后才写入加密库。请使用可信且不含 VPN 登录信息的本地文件。", fields) {
		return
	}
	path := filepath.Clean(strings.TrimSpace(fields[1].Value))
	if !filepath.IsAbs(path) || strings.HasPrefix(path, "\\") || !strings.EqualFold(filepath.Ext(path), ".json") {
		showError(errors.New("请填写本机 JSON 文件的绝对路径"))
		return
	}
	data, e := windowsdesktop.ReadUserFile(path)
	if e != nil {
		showError(errors.New("无法读取本地文件"))
		return
	}
	defer clear(data)
	s, e := loadStore(tray.options.dir)
	if e != nil {
		showError(errLibrary)
		return
	}
	lib, e := s.Text()
	if e != nil || tray.catalog.checkSnapshot(lib) != nil {
		showError(errChanged)
		reloadCatalog()
		return
	}
	preview, n, e := previewLocal(lib, fields[0].Value, data)
	if e != nil {
		showError(e)
		return
	}
	if !message("确认导入", fmt.Sprintf("%s\n\n线路 %d 条　规则集 %d 个　场景 %d 个\n警告 %d 项\n\n确认添加此来源？", safeLabel(fields[0].Value), n.Lines, n.Rules, n.Scenarios, n.Warnings), 0x124) {
		return
	}
	next, e := config.CommitProfileLibraryPreview(lib, preview)
	if e != nil {
		showError(errLibrary)
		return
	}
	updated, e := projectLibrary(next)
	if e != nil {
		showError(e)
		return
	}
	if !tray.canStart() || s.Save(next) != nil {
		showError(errChanged)
		reloadCatalog()
		return
	}
	tray.catalog = updated
	refreshTray()
}
