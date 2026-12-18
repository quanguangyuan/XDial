package main

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

// The documentation address is only a route-table lookup, never dialed.
var regionPath = gatewayPath(netip.MustParseAddr("192.0.2.1"), 0)

func regionOnPath(ctx context.Context, path networkPath) string {
	if !path.valid() {
		return ""
	}
	row, e := winipcfg.LUID(path.luid).Interface()
	if e != nil || row.InterfaceAndOperStatusFlags&winipcfg.IAOSFHardwareInterface == 0 {
		return ""
	}
	nic, e := net.InterfaceByIndex(int(row.InterfaceIndex))
	if e != nil {
		return ""
	}
	bind := bindUplink(nic, path.source)
	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: path.source.AsSlice()}, Control: func(_, _ string, raw syscall.RawConn) error {
		var err error
		if e := raw.Control(func(fd uintptr) { err = bind(int(fd)) }); e != nil {
			return e
		}
		return err
	}}
	transport := &http.Transport{DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 16384, DialContext: func(ctx context.Context, _, address string) (net.Conn, error) {
		return dialer.DialContext(ctx, "tcp4", address)
	}}
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return lookupRegion(ctx, 1500*time.Millisecond, func(ctx context.Context, url string) string { return fetchRegion(ctx, client, url) })
}
