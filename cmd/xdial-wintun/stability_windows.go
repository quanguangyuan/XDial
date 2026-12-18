package main

import (
	"context"
	"net/netip"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

var getBestRoute = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetBestRoute2")

type pathReader func() networkPath

// Query the route to the actual numeric gateway. For IP_UNICAST_IF use the
// same interface constraint even when Windows prefers another default route.
func gatewayPath(gateway netip.Addr, bound uint32) pathReader {
	return func() networkPath {
		idx := bound
		var dst, source winipcfg.RawSockaddrInet
		var row winipcfg.MibIPforwardRow2
		if !gateway.Is4() || dst.SetAddr(gateway) != nil {
			return networkPath{}
		}
		if idx == 0 && windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: gateway.As4()}, &idx) != nil {
			return networkPath{}
		}
		status, _, _ := getBestRoute.Call(0, uintptr(idx), 0, uintptr(unsafe.Pointer(&dst)), 0, uintptr(unsafe.Pointer(&row)), uintptr(unsafe.Pointer(&source)))
		if status != 0 || idx == 0 || row.InterfaceIndex != idx || row.InterfaceLUID == 0 {
			return networkPath{}
		}
		nic, err := row.InterfaceLUID.Interface()
		if err != nil || nic.InterfaceIndex != idx || nic.OperStatus != winipcfg.IfOperStatusUp {
			return networkPath{}
		}
		return networkPath{luid: uint64(row.InterfaceLUID), network: nic.NetworkGUID.String(), source: source.Addr(), hop: row.NextHop.Addr()}
	}
}

// Both persistent entry points watch the original path. Only the tray has
// power notifications and session events. A timer gap also forces rechecking.
func watchConnection(ctx context.Context, done <-chan struct{}, name string, target netip.Prefix, original networkPath, read pathReader, s *traySession) error {
	monitor := pathMonitor{original: original, last: time.Now()}
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return errLost
		case <-ctx.Done():
			return nil
		case <-tick.C:
			if s != nil && s.stopped() {
				return nil
			}
			if !ownsRoute(name, target) {
				return errRoute
			}
			wake := false
			if s != nil {
				r, e := windows.WaitForSingleObject(s.resume, 0)
				if e != nil {
					return errLost
				}
				wake = r == windows.WAIT_OBJECT_0
			}
			before := monitor.pending()
			path := read()
			if err := monitor.check(time.Now(), path, wake); err != nil {
				return err
			}
			if s != nil && before != monitor.pending() {
				if monitor.pending() {
					if windows.SetEvent(s.checking) != nil {
						return errLost
					}
				} else if windows.ResetEvent(s.checking) != nil || windows.SetEvent(s.restored) != nil {
					return errLost
				}
			}
		}
	}
}
