//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"

	"github.com/kafeifei/xdial/core/libbox"
	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

// Refuse an existing non-default route covering the requested host. A failed
// lookup must never be interpreted as a free destination.
func routeAvailable(target netip.Prefix) bool {
	rows, err := winipcfg.GetIPForwardTable2(windows.AF_INET)
	if err != nil {
		return false
	}
	for _, row := range rows {
		p := row.DestinationPrefix.Prefix()
		if p.Bits() > 0 && p.Overlaps(target) {
			return false
		}
	}
	return true
}

func ownsRoute(name string, target netip.Prefix) bool {
	nic, err := net.InterfaceByName(name)
	if err != nil || nic.Flags&net.FlagUp == 0 {
		return false
	}
	var idx uint32
	if windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: target.Addr().As4()}, &idx) != nil || idx != uint32(nic.Index) {
		return false
	}
	rows, err := winipcfg.GetIPForwardTable2(windows.AF_INET)
	if err != nil {
		return false
	}
	for _, r := range rows {
		if r.InterfaceIndex == idx && r.DestinationPrefix.Prefix() == target {
			return true
		}
	}
	return false
}

func withdrawn(name string, target netip.Prefix) bool {
	interfaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, nic := range interfaces {
		if nic.Name == name {
			return false
		}
	}
	return routeAvailable(target)
}

// This measures session and route lifetime only. No probe is sent to the
// private destination. Cleanup is attempted on every path, including Ctrl+C.
func verifyAndStop(ctx context.Context, client *libbox.Libbox, name string, target netip.Prefix) (result error) {
	defer func() {
		stopErr := client.Stop()
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			if withdrawn(name, target) {
				if stopErr != nil {
					result = errors.Join(result, errors.New("client stop failed"))
					return
				}
				fmt.Println("local_stop_ok adapter_and_route_withdrawn")
				return
			}
		}
		result = errors.Join(result, errors.New("cleanup unverified"))
	}()
	if !ownsRoute(name, target) {
		return errors.New("adapter route not active")
	}
	fmt.Println("session_started adapter_route_active")
	done := client.ForegroundSessionClosed()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		return errors.New("VPN session closed early")
	case <-time.After(5 * time.Second):
	}
	if !ownsRoute(name, target) {
		return errors.New("adapter route lost")
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		return errors.New("VPN session closed early")
	default:
		return nil
	}
}
