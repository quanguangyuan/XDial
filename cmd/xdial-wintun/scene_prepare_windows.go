package main

import (
	"context"
	"net"
	"time"

	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

func checkSceneVPN(ctx context.Context, path networkPath, sel systemSelection) error {
	account, err := readAccount(sel.slot())
	if err != nil || account.Server != sel.server {
		return errChanged
	}
	account = savedAccount{}
	host, err := gatewayHost(sel.server)
	if err != nil {
		return err
	}
	row, err := winipcfg.LUID(path.luid).Interface()
	if err != nil {
		return err
	}
	nic, err := net.InterfaceByIndex(int(row.InterfaceIndex))
	if err != nil {
		return err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if err != nil {
		return err
	}
	for _, ip := range ips {
		if ctx.Err() != nil || regionPath() != path {
			return errOffline
		}
		if ip.IsGlobalUnicast() {
			if _, err = probeUplink(ctx, nic, host, sel.server, ip.Unmap()); err == nil {
				return nil
			}
		}
	}
	return errOffline
}

// Runs on the observation goroutine. Discard late results on disconnect,
// a second network change or a changed catalog, including same-route Wi-Fi.
func prepareObservedScene(ctx context.Context, r wifiReading, c catalog, lib string, policy autoPolicy) wifiReading {
	pick, err := policy.pick(r.name, r.country)
	if err != nil || pick.ID == "" || pick.ID == c.active {
		return r
	}
	path := regionPath()
	if !path.valid() || (r.path.valid() && r.path != path) {
		return r
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	err = prepareAutoScene(ctx, lib, pick.ID, func(ctx context.Context, sel systemSelection) error { return checkSceneVPN(ctx, path, sel) })
	if err != nil || ctx.Err() != nil {
		return r
	}
	if regionPath() != path || (c.hasWifi && connectedWifi().name != r.name) {
		return wifiReading{}
	}
	r.prepared = pick.ID
	r.path = path
	return r
}
