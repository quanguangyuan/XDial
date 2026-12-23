package main

import (
	"fmt"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/kafeifei/xdial/core/windowsdesktop"
)

var getSaveFileName = windows.NewLazySystemDLL("comdlg32.dll").NewProc("GetSaveFileNameW")

// openFileName is OPENFILENAMEW. Field order and widths follow commdlg.h;
// Go's natural alignment matches the Windows x64 and ARM64 layout.
type openFileName struct {
	structSize      uint32
	owner           uintptr
	instance        uintptr
	filter          *uint16
	customFilter    *uint16
	maxCustomFilter uint32
	filterIndex     uint32
	file            *uint16
	maxFile         uint32
	fileTitle       *uint16
	maxFileTitle    uint32
	initialDir      *uint16
	title           *uint16
	flags           uint32
	fileOffset      uint16
	fileExtension   uint16
	defExt          *uint16
	custData        uintptr
	hook            uintptr
	templateName    *uint16
	reserved        uintptr
	reservedFlags   uint32
	flagsEx         uint32
}

// OPENFILENAMEW accepts a double-NUL-terminated list of label/pattern pairs.
func jsonFileFilter() []uint16 {
	return utf16.Encode([]rune("JSON 配置 (*.json)\x00*.json\x00\x00"))
}

// saveFileDialog shows the standard Save As dialog. Windows asks before
// replacing an existing file. Cancel returns false.
func saveFileDialog(owner uintptr, title, name string) (string, bool) {
	buf := make([]uint16, 4096)
	initial, _ := windows.UTF16FromString(name)
	if len(initial) >= len(buf) {
		return "", false
	}
	copy(buf, initial)
	filter := jsonFileFilter()
	ofn := openFileName{
		owner:   owner,
		filter:  &filter[0],
		file:    &buf[0],
		maxFile: uint32(len(buf)),
		title:   wide(title),
		defExt:  wide("json"),
		// OFN_OVERWRITEPROMPT | OFN_HIDEREADONLY | OFN_NOCHANGEDIR |
		// OFN_PATHMUSTEXIST | OFN_NOREADONLYRETURN | OFN_EXPLORER |
		// OFN_DONTADDTORECENT
		flags:       0x2 | 0x4 | 0x8 | 0x800 | 0x8000 | 0x80000 | 0x02000000,
		filterIndex: 1,
	}
	ofn.structSize = uint32(unsafe.Sizeof(ofn))
	if r, _, _ := getSaveFileName.Call(uintptr(unsafe.Pointer(&ofn))); r == 0 {
		return "", false
	}
	return windows.UTF16ToString(buf), true
}

// exportConfig writes one source as the Mac 导出配置 document. It never
// changes the library and never connects.
func exportConfig() {
	c, dir, phase := tray.catalog, tray.options.dir, tray.phase
	current := func() bool {
		return !tray.quitting && !previewOnly() && !tray.previewLocked && tray.options.dir == dir && tray.canStart() && tray.phase == phase && c.revision == tray.catalog.revision
	}
	if !current() || tray.menu || len(c.sources) == 0 {
		return
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	owner := dialogOwner()
	rows := c.sourceChoices()
	items := []menuItem{{title: "选择要导出的配置 · 勾选表示当前编辑来源", disabled: true}}
	for _, row := range rows {
		items = append(items, menuItem{title: fmt.Sprintf("%d. %s", row.ordinal, row.label), checked: row.id == c.editorID})
	}
	i := pickForWindow(owner, items)
	if !current() || i < 1 || i >= len(items) {
		return
	}
	source := c.sources[rows[i-1].ordinal-1]
	if !message("导出配置", exportNotice(source.Name), 0x24) || !current() {
		return
	}
	lib, err := currentLibrary()
	if err != nil {
		showError(err)
		return
	}
	data, name, err := exportSource(lib, source.ID)
	if err != nil {
		showError(err)
		return
	}
	defer clear(data)
	path, ok := saveFileDialog(owner, "导出配置", name)
	if !ok || !current() {
		return
	}
	if err = writeExport(path, data); err != nil {
		showError(err)
		return
	}
	message("导出配置", fmt.Sprintf("已导出「%s」。\n%s\n\n可在 Windows 或 Mac 版 XDial 中从文件导入；使用前补填密码和密钥。", source.Name, path), 0x40)
}

// restoreDefaultConfig follows the Mac 恢复默认配置: disconnected only,
// confirmed, and a fresh-install library for this edition. The old library
// stays beside the new one. Saved accounts and the system network are left
// alone.
func restoreDefaultConfig() {
	c, dir, phase := tray.catalog, tray.options.dir, tray.phase
	connected := func() bool { return tray.homeSession || recState().desired }
	current := func() bool {
		return !tray.quitting && !previewOnly() && !tray.previewLocked && tray.options.dir == dir && tray.phase == phase && c.revision == tray.catalog.revision
	}
	if !current() || tray.menu {
		return
	}
	if err := restoreAllowed(tray.trayView, connected()); err != nil {
		showError(err)
		return
	}
	tray.menu = true
	defer func() { tray.menu = false }()
	// MB_YESNO | MB_ICONWARNING | MB_DEFBUTTON2
	if !message("恢复默认配置？", restoreNotice(), 0x134) || !current() {
		return
	}
	if err := restoreAllowed(tray.trayView, connected()); err != nil {
		showError(err)
		return
	}
	restored, backup, err := c.restoreDefaults(dir, windowsdesktop.DPAPIKeys{Dir: dir}, employeeProfile, time.Now())
	if err != nil {
		showError(err)
		if err == errChanged {
			reloadCatalog()
		}
		return
	}
	tray.catalog = restored
	tray.latencyDemo = latencyJobs{}
	tray.trayView = trayView{}
	resetWifi()
	refreshTray()
	message("恢复默认配置", "已恢复默认配置。原配置库已备份到：\n"+backup, 0x40)
}
