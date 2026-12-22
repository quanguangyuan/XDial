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
	return dialogAccepted(messageResult(title, body, flags))
}
func messageResult(title, body string, flags uintptr) uintptr {
	r, _, _ := user32.NewProc("MessageBoxW").Call(dialogOwner(), uintptr(unsafe.Pointer(wide(uiText(body)))), uintptr(unsafe.Pointer(wide(uiText(title)))), flags)
	return r
}
func showError(e error) { message("XDial", e.Error(), 0x30) }
func reloadCatalog() {
	if previewOnly() || !tray.canEdit() {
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
	if !tray.canEdit() {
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
	if tray.canStart() {
		tray.trayView = trayView{}
	} else {
		noteLiveEdit()
	}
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
		caption := wide(strings.ReplaceAll(uiText(item.title), "&", "&&"))
		if ok, _, _ := user32.NewProc("AppendMenuW").Call(m, flags, uintptr(i+1), uintptr(unsafe.Pointer(caption))); ok == 0 {
			user32.NewProc("DestroyMenu").Call(m)
			return 0
		}
	}
	return m
}

func pick(items []menuItem) int {
	return pickForWindow(dialogOwner(), items)
}

func pickForWindow(owner uintptr, items []menuItem) int {
	m := createTrayMenu(items)
	if m == 0 {
		return -1
	}
	defer user32.NewProc("DestroyMenu").Call(m)
	var pt point
	user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	if owner == tray.hwnd && !visible() {
		showTray()
	}
	user32.NewProc("SetForegroundWindow").Call(owner)
	id, _, _ := user32.NewProc("TrackPopupMenu").Call(m, 0x182, uintptr(pt.X), uintptr(pt.Y), 0, owner, 0)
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
	if lines {
		sel := browseLines(tray.catalog, !tray.canEdit(), pick, lineBrowserSearch, showSceneForm)
		if sel.server != "" {
			showLineAccount(sel)
		}
		return
	}
	switch sceneEntryAction(homeMode(), tray.trayView, tray.options.rules) {
	case sceneDisconnectFirst:
		message("切换场景", errSceneConnected.Error(), 0x40)
		return
	}
	if tray.phase == trayOnline && tray.options.rules {
		message("当前网段策略", tray.catalog.description()+"\n\n本次使用场景网段顺序，仅接管指定地址。直连将被阻断。请先断开再切换场景。", 0x40)
		return
	}
	if tray.phase == trayOnline {
		onlineSceneMenu()
		return
	}
	if !tray.canStart() {
		message("当前连接", tray.catalog.description()+"\n\n断开后可编辑配置。已连接时可用 F2 比较场景。", 0x40)
		return
	}
	c := tray.catalog
	choice := chooseScene(c, pick, sceneFilterSearch)
	switch choice.op {
	case "new":
		showSceneForm(sceneRow{})
	case "select":
		if choice.scene.id != c.active || c.automatic {
			changeOnce(catalogEdit{op: "select", id: choice.scene.id})
		}
	case "edit":
		showSceneForm(choice.scene)
	case "move":
		if edit, ok := chooseSceneMove(c, choice.scene.id, pick); ok && c.revision == tray.catalog.revision && tray.canStart() {
			changeOnce(edit)
		}
	case "copy":
		fields := []formField{{Label: "副本名称", Value: choice.scene.name + " 副本"}}
		for actionForm(tray.hwnd, "复制场景 · "+c.sceneLabel(choice.scene), "沿用默认线路和规则映射，共享线路与规则。不复制自动匹配条件，不切换当前场景。", fields, "复制") {
			if c.revision != tray.catalog.revision || !tray.canStart() {
				showError(errChanged)
				return
			}
			err := applyChange(catalogEdit{op: "copyScene", id: choice.scene.id, name: fields[0].Value})
			if err == nil {
				return
			}
			showError(err)
			if errors.Is(err, errChanged) {
				reloadCatalog()
				return
			}
			if !errors.Is(err, errCopyName) {
				return
			}
		}
	case "remove":
		reviewSceneRemoval(c, choice.scene.id, func(body string) bool { return message("删除场景", body, 0x134) }, changeOnce)
	}
}
func showVPNForm(l lineRow, ordinal int, form func(uintptr, string, string, []formField) bool, save func(catalogEdit) error) {
	title := "编辑 VPN 线路"
	hint := ""
	if l.id == "" {
		title = "添加 AnyConnect"
	} else {
		if l.kind != "vpn" || l.remote || ordinal < 1 || ordinal > len(tray.catalog.lines) || tray.catalog.lines[ordinal-1] != l {
			return
		}
		title += fmt.Sprintf(" · F3 #%d", ordinal)
	}
	if l.protected {
		hint = "线路已有账号，服务器地址只读。要更换地址，请新增线路。"
	}
	fields := l.vpnFields(ordinal, tray.catalog.lineUses[l.id])
	resourceForm(catalogEdit{op: "vpn", id: l.id}, title, hint, fields, l.readVPNFields, form, save, showError)
}

func showSceneForm(sc sceneRow) {
	c := tray.catalog
	title := "保存前预览 · " + c.sceneLabel(sc)
	if sc.id == "" {
		title = "保存前预览 · 新建场景"
	}
	editSceneForm(c, sc, editForm, func(body string) bool {
		return message(title, body, 0x134)
	}, applyChange)
}

func editSceneForm(c catalog, sc sceneRow, form func(uintptr, string, string, []formField) bool, confirm func(string) bool, save func(catalogEdit) error) {
	phase, sample := tray.phase, previewOnly()
	current := func() bool {
		return !tray.quitting && tray.canEdit() && tray.phase == phase && tray.catalog.revision == c.revision && previewOnly() == sample
	}
	if !current() || c.mappings[sc.id].remote {
		return
	}
	title := "编辑场景 · " + c.sceneLabel(sc)
	hint := "更换默认线路会保留原有规则。"
	selected := sc.defaultID
	if sc.id == "" {
		title = "新建场景"
		hint = "选用新场景会关闭自动选择。"
		if selected == "" {
			selected = c.selected().id
		} else if !c.line(selected).canStartScene() {
			return
		}
	}
	fields := []formField{{Label: "场景名称", Value: sc.name}}
	rows := c.outletChoices(sc.defaultID)
	if sc.subscriptionDefault {
		hint = "沿用订阅默认出口，仅修改场景名称和图标。"
	} else {
		if len(rows) == 0 {
			return
		}
		fields = outletFields(fields[0], "默认线路", rows, selected, sc.id == "")
		if sc.id == "" && c.scene(c.active).id != "" {
			choice := 0
			// A live session keeps its scene; select it after disconnecting.
			if sc.defaultID != "" || !tray.canStart() {
				choice = 1
			}
			fields = append(fields, formField{Label: "保存后", Selected: choice, Choices: []string{"选中新场景，关闭自动选择", "仅新建，保留当前场景和自动选择设置"}})
		}
	}
	// The icon picker uses the Mac catalog and is the last field, so the
	// positions of the name, outlet and 保存后 fields stay unchanged.
	iconChoices, iconKeys, iconSelected := sceneIconChoices(sc)
	fields = append(fields, formField{Label: "图标", Selected: iconSelected, Choices: iconChoices})
	iconField := len(fields) - 1
	for current() && form(tray.hwnd, title, hint, fields) {
		if !current() {
			return
		}
		edit := catalogEdit{op: "scene", id: sc.id, name: fields[0].Value, previousLineID: sc.defaultID, lineID: sc.defaultID}
		edit.icon, edit.iconSet = sceneIconEdit(sc, iconKeys, fields[iconField].Selected)
		if sc.id == "" {
			edit.previousLineID = ""
		}
		if !sc.subscriptionDefault {
			j := fields[2].Selected
			if j < 0 || j >= len(rows) {
				return
			}
			edit.lineID = rows[j].id
			if sc.id == "" && iconField == 4 {
				if fields[3].Selected < 0 || fields[3].Selected > 1 {
					return
				}
				edit.keepSelection = fields[3].Selected == 1
			}
			if sc.id == "" || edit.lineID != sc.defaultID {
				body, ok := c.sceneEditPreview(edit)
				if !ok {
					return
				}
				if !confirm(body) {
					continue
				}
				if !current() {
					return
				}
			}
		}
		e := save(edit)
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

func importLocal(update bool) {
	c, dir, phase := tray.catalog, tray.options.dir, tray.phase
	current := func() bool {
		return !tray.quitting && !previewOnly() && tray.options.dir == dir && tray.canStart() && tray.phase == phase && c.revision == tray.catalog.revision
	}
	if !current() || tray.menu {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	fields := []formField{{Label: "来源名称"}, {Label: "本机 JSON 配置文件的完整路径"}}
	title := "导入本地配置"
	if update {
		if c.remoteEditor || c.editorID == "" {
			return
		}
		title = "更新当前本地来源"
		fields[0] = formField{Label: "当前编辑来源", ReadOnly: true, Value: c.editor}
	}
	if !actionForm(tray.hwnd, title, "先预览，确认后才写入加密库。请使用可信且不含 VPN 登录信息的本地文件。", fields, "预览") || !current() {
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
	s, e := loadStore(dir)
	if e != nil {
		showError(errLibrary)
		return
	}
	updated, e := c.reviewSource(s, fields[0].Value, data, update, current, func(body string) bool { return message(title, body, 0x124) })
	if e != nil {
		if current() {
			showError(e)
			if e == errChanged {
				reloadCatalog()
			}
		}
		return
	}
	if updated.revision == c.revision {
		return
	}
	tray.catalog = updated
	refreshTray()
}
