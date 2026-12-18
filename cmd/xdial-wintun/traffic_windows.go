package main

import (
	"net/netip"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

// Read interface octets without generating traffic. Reject ambiguous host
// routes, stale rows and a best route pointing elsewhere.
func readTraffic(target netip.Prefix) trafficSample {
	if !target.IsValid() || !target.Addr().Is4() || target.Bits() != 32 {
		return trafficSample{}
	}
	rows, err := winipcfg.GetIPForwardTable2(windows.AF_INET)
	if err != nil {
		return trafficSample{}
	}
	var route *winipcfg.MibIPforwardRow2
	for i := range rows {
		if rows[i].DestinationPrefix.Prefix() != target {
			continue
		}
		if route != nil {
			return trafficSample{}
		}
		route = &rows[i]
	}
	if route == nil || route.InterfaceLUID == 0 {
		return trafficSample{}
	}
	nic, err := route.InterfaceLUID.Interface()
	if err != nil || nic.InterfaceLUID != route.InterfaceLUID || nic.InterfaceIndex != route.InterfaceIndex || nic.OperStatus != winipcfg.IfOperStatusUp || !strings.HasPrefix(nic.Alias(), "XDial-") || nic.InterfaceGUID == (windows.GUID{}) {
		return trafficSample{}
	}
	var best uint32
	if windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: target.Addr().As4()}, &best) != nil || best != nic.InterfaceIndex {
		return trafficSample{}
	}
	return trafficSample{id: nic.InterfaceGUID.String(), down: nic.InOctets, up: nic.OutOctets}
}

func sampleTraffic() {
	s := readTraffic(tray.options.target)
	tray.traffic.observe(time.Now(), s)
}

func showTraffic() {
	message("最近一次连接的流量", tray.traffic.totals()+"\n\n下载 ↓   上传 ↑\n仅统计临时网卡连续有效采样间的字节数。采样中断或计数重置时跳过该区间。下次连接时清零。", 0x40)
}
