package main

import (
	"strconv"
	"strings"
)

// Stamped at link time from a clean checkout. Never infer the running version
// from a shortcut, installation directory or configuration library.
var buildRevision string

// Stamped by the packager with buildRevision. The name follows the Android
// versionName; the build number alone orders updates, like versionCode.
var buildVersion, buildNumber string

type appVersion struct {
	name  string // three numeric parts, such as 0.1.0
	build int
}

// parseAppVersion accepts what the packager writes and Windows can show as a
// four-part file version: every part a decimal number up to 65535.
func parseAppVersion(name, build string) (appVersion, bool) {
	parts := strings.Split(name, ".")
	if len(parts) != 3 {
		return appVersion{}, false
	}
	for _, p := range append(parts, build) {
		if !versionPart(p) {
			return appVersion{}, false
		}
	}
	n, _ := strconv.Atoi(build)
	if n < 1 {
		return appVersion{}, false
	}
	return appVersion{name: name, build: n}, true
}

func versionPart(p string) bool {
	if p == "" || len(p) > 5 || (len(p) > 1 && p[0] == '0') {
		return false
	}
	for _, c := range p {
		if c < '0' || c > '9' {
			return false
		}
	}
	n, _ := strconv.Atoi(p)
	return n <= 65535
}

// label is what the panel, settings and update prompts show: 0.1.0 (1187).
func (v appVersion) label() string { return v.name + " (" + strconv.Itoa(v.build) + ")" }

// dotted is the Windows form written to Programs and Features: 0.1.0.1187.
func (v appVersion) dotted() string { return v.name + "." + strconv.Itoa(v.build) }

// runningVersion is only trusted next to a valid revision.
func runningVersion() (appVersion, bool) {
	if runningRevision() == "unknown" {
		return appVersion{}, false
	}
	return parseAppVersion(buildVersion, buildNumber)
}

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
	if v, ok := runningVersion(); ok {
		return v.label() + " · " + rev[:7]
	}
	return "Wintun 实验版 · " + rev[:7]
}

// settingsVersion is the 关于与更新 value: the version alone when stamped.
func settingsVersion() string {
	if v, ok := runningVersion(); ok {
		return v.label()
	}
	return panelVersion()
}

func diagnosticVersion() string {
	rev := runningRevision()
	if rev == "unknown" {
		return "XDial Wintun 实验版 · 未标版本"
	}
	if v, ok := runningVersion(); ok {
		return "XDial Wintun 实验版 · " + v.label() + " · " + rev
	}
	return "XDial Wintun 实验版 · " + rev
}
