package main

// Stamped at link time from a clean checkout. Never infer the running version
// from a shortcut, installation directory or configuration library.
var buildRevision string

func runningRevision() string {
	if len(buildRevision) != 40 {
		return "unknown"
	}
	for _, c := range buildRevision {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return "unknown"
		}
	}
	return buildRevision
}

func panelVersion() string {
	rev := runningRevision()
	if rev == "unknown" {
		return "Wintun 实验版 · 未标版本"
	}
	return "Wintun 实验版 · " + rev[:7]
}

func diagnosticVersion() string {
	rev := runningRevision()
	if rev == "unknown" {
		return "XDial Wintun 实验版 · 未标版本"
	}
	return "XDial Wintun 实验版 · " + rev
}
