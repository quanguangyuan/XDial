package main

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

// adapterFacts reads the session adapter's addresses and DNS servers by its
// alias. It only queries the local IP Helper tables and sends nothing.
func adapterFacts(alias string) (addresses, dns []string) {
	if alias == "" {
		return nil, nil
	}
	rows, err := winipcfg.GetIfTable2Ex(0)
	if err != nil {
		return nil, nil
	}
	var luid winipcfg.LUID
	for _, n := range rows {
		if n.Alias() == alias && n.OperStatus == winipcfg.IfOperStatusUp && n.InterfaceGUID != (windows.GUID{}) {
			luid = n.InterfaceLUID
			break
		}
	}
	if luid == 0 {
		return nil, nil
	}
	if table, err := winipcfg.GetUnicastIPAddressTable(windows.AF_UNSPEC); err == nil {
		for _, r := range table {
			if a := r.Address.Addr(); r.InterfaceLUID == luid && a.IsValid() && !a.IsLinkLocalUnicast() {
				addresses = append(addresses, a.String())
			}
		}
	}
	if servers, err := luid.DNS(); err == nil {
		for _, ip := range servers {
			dns = append(dns, ip.Unmap().String())
		}
	}
	return addresses, dns
}

// showConnectionDetails is the read-only 连接详情 view of the running home
// dial, reached from the expanded panel footer or the notification-area menu.
func showConnectionDetails() {
	if !tray.homeSession || tray.phase != trayOnline || tray.menu {
		return
	}
	now := time.Now()
	addresses, dns := adapterFacts(home.alias)
	live := liveFacts{since: tray.since, now: now, addresses: addresses, dns: dns, reach: home.reach(tray.phase), traffic: tray.traffic}
	live.socksListening, live.socksConfigured = socksShareListening(home.facts.socksPort)
	message("连接详情", home.facts.details(live), 0x40)
}

// socksShareListening reports whether the session worker process listens on
// 127.0.0.1:port. configured is false when it cannot be determined.
func socksShareListening(port int) (listening, configured bool) {
	if port <= 0 || tray.session.proc == 0 {
		return false, false
	}
	pid, err := windows.GetProcessId(tray.session.proc)
	if err != nil || pid == 0 {
		return false, false
	}
	const ownerPIDListener = 3
	var size uint32
	rc, _, _ := tcpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, ownerPIDListener, 0)
	if rc != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) || size < 4 || size > 16<<20 {
		return false, false
	}
	size += 4096
	data := make([]byte, size)
	if rc, _, _ = tcpTable.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, ownerPIDListener, 0); rc != 0 {
		return false, false
	}
	return listenerOwnedBy(data[:size], port, pid)
}
