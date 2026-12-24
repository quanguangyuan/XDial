//go:build windows

package main

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// A built-in Administrator with EnableLUA=0 has no split token. Explorer,
// shortcuts and their children are all elevated even when the user did not
// choose "Run as administrator". Treat that as the desktop user's normal
// launch mode. A missing or unreadable policy keeps the safer default.
func uacDisabled() bool {
	k, e := registry.OpenKey(registry.LOCAL_MACHINE, "SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Policies\\System", registry.QUERY_VALUE|registry.WOW64_64KEY)
	if e != nil {
		return false
	}
	defer k.Close()
	v, _, e := k.GetIntegerValue("EnableLUA")
	return e == nil && v == 0
}

func elevatedDesktopRejected() bool {
	return windows.GetCurrentProcessToken().IsElevated() && !uacDisabled()
}
