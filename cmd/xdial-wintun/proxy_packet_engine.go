//go:build windows || (linux && !android && xdial_wintun_engine)

package main

import "github.com/kafeifei/xdial/core/libbox"

// A proxy-only scene starts with StartStandalone. No VPN session is lent
// to the engine, so even an accidental VPN start fails before it can dial.
func newProxyPacketEngine(open libbox.TunOpener) *libbox.Libbox {
	return libbox.NewWintunPacketSession(nil, nil, nil, open)
}
