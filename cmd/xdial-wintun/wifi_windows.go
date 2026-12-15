package main

import (
	"strings"
	"time"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Native Wi-Fi returns counted byte strings, not zero-terminated UTF-16.
// Inspect only the current connection. Never scan, enumerate profiles or
// infer the WLAN name from an adapter or a saved profile name.
type wlanInterface struct {
	id          windows.GUID
	description [256]uint16
	state       uint32
}
type wlanConnectionHead struct {
	state, mode uint32
	profile     [256]uint16
	length      uint32
	ssid        [32]byte
}
type wifiReading struct {
	name        string
	unavailable bool
}

func connectionName(h *wlanConnectionHead) wifiReading {
	if h == nil || h.state != 1 || h.length == 0 || h.length > 32 {
		return wifiReading{unavailable: true}
	}
	v := string(h.ssid[:h.length])
	if !utf8.ValidString(v) || strings.ContainsRune(v, 0) || strings.TrimSpace(v) == "" {
		return wifiReading{unavailable: true}
	}
	return wifiReading{name: v}
}
func connectedWifi() wifiReading {
	failed := wifiReading{unavailable: true}
	dll := windows.NewLazySystemDLL("wlanapi.dll")
	open, closeHandle := dll.NewProc("WlanOpenHandle"), dll.NewProc("WlanCloseHandle")
	enum, query, free := dll.NewProc("WlanEnumInterfaces"), dll.NewProc("WlanQueryInterface"), dll.NewProc("WlanFreeMemory")
	for _, proc := range []*windows.LazyProc{open, closeHandle, enum, query, free} {
		if proc.Find() != nil {
			return failed
		}
	}
	var version uint32
	var handle uintptr
	if code, _, _ := open.Call(2, 0, uintptr(unsafe.Pointer(&version)), uintptr(unsafe.Pointer(&handle))); code != 0 {
		return failed
	}
	defer closeHandle.Call(handle, 0)
	var list *struct {
		count, index uint32
		first        wlanInterface
	}
	if code, _, _ := enum.Call(handle, 0, uintptr(unsafe.Pointer(&list))); code != 0 || list == nil {
		return failed
	}
	defer free.Call(uintptr(unsafe.Pointer(list)))
	if list.count > 256 {
		return failed
	}
	var active *windows.GUID
	if list.count == 0 {
		return wifiReading{}
	}
	interfaces := unsafe.Slice(&list.first, int(list.count))
	for i := range interfaces {
		nic := &interfaces[i]
		if nic.state != 1 {
			continue
		}
		if active != nil {
			return failed
		}
		active = &nic.id
	}
	if active == nil {
		return wifiReading{}
	}
	var size uint32
	var head *wlanConnectionHead
	const currentConnection = 7 // wlan_intf_opcode_current_connection
	if code, _, _ := query.Call(handle, uintptr(unsafe.Pointer(active)), currentConnection, 0, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&head)), 0); code != 0 || head == nil {
		return failed
	}
	defer free.Call(uintptr(unsafe.Pointer(head)))
	if uintptr(size) < unsafe.Sizeof(*head) {
		return failed
	}
	return connectionName(head)
}

// All session state belongs to the window thread. Results from an older
// library, a manual choice or an interrupted observation are discarded.
type wifiSession struct {
	armed    bool
	status   string
	next     time.Time
	pending  <-chan wifiReading
	revision [32]byte
}

var wifi wifiSession

func resetWifi() { wifi = wifiSession{} }
func pollWifi() {
	c := tray.catalog
	if !c.automatic || previewOnly() || tray.quitting {
		resetWifi()
		return
	}
	if !wifi.armed {
		return
	}
	if tray.menu || formDraft != nil || tray.phase != trayIdle || !visible() || !c.hasWifi {
		wifi.revision = [32]byte{}
		wifi.next = time.Time{}
		return
	}
	if wifi.pending == nil {
		if time.Now().Before(wifi.next) {
			return
		}
		result := make(chan wifiReading, 1)
		wifi.pending = result
		wifi.revision = c.revision
		go func() { result <- connectedWifi() }()
		return
	}
	select {
	case r := <-wifi.pending:
		wifi.pending = nil
		if wifi.revision != c.revision {
			return
		}
		wifi.next = time.Now().Add(10 * time.Second)
		processWifi(r)
	default:
	}
}
func processWifi(r wifiReading) {
	defer refreshTray()
	if r.unavailable {
		wifi.armed = false
		wifi.status = "Wi-Fi 不可用，检查权限或连接"
		return
	}
	if r.name == "" {
		wifi.status = "未连接 Wi-Fi，保持选择"
		return
	}
	lib, err := currentLibrary()
	if err != nil {
		wifi.armed = false
		wifi.status = "无法读取配置库"
		return
	}
	p, err := tray.catalog.policy(lib)
	if err != nil {
		wifi.armed = false
		wifi.status = "配置已变更，请刷新"
		return
	}
	result, err := p.pick(r.name, "")
	if err != nil {
		wifi.armed = false
		wifi.status = "无法匹配，保持选择"
		return
	}
	if result.ID == "" {
		wifi.status = "Wi-Fi 未匹配，保持选择"
		return
	}
	if result.ID != tray.catalog.active {
		if err = applyChange(catalogEdit{op: "automatic", id: result.ID, enabled: true}); err != nil {
			wifi.armed = false
			wifi.status = "选择未保存，请刷新"
			return
		}
	}
	wifi.status = "Wi-Fi 已匹配"
}
