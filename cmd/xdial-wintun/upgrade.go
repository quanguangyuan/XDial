package main

import "strings"

// Exit codes of -upgrade-adapter. The service installer maps each one to
// its own message and rollback step.
// They stay clear of the Go runtime's 2 and the tray exit codes.
const (
	upgradeRefused  = 40 // Nothing changed. The user must uninstall first.
	upgradeRestored = 41 // The previous service is running again.
	upgradeBroken   = 42 // The service could not be put back into Running.
)

const (
	installedGUI       = "xdial-wintun-tray.exe"
	installedUninstall = "Uninstall.exe"
	// The installer renames the previous files to these names while it
	// copies the new ones, and removes them once the service runs again.
	upgradeBackup = ".upgrade-old"
)

// installFacts is what the uninstall registration and the installation
// directory say about an existing installation.
type installFacts struct {
	location, uninstall, name, version string
	// XDialBuild: the edition and revision, such as Employee-5c3b8db. Older
	// installers had no such value and wrote it as DisplayVersion instead.
	build string
	// Directory entries. Subdirectories carry a trailing backslash.
	entries []string
}

// upgradeAllowed accepts only an installation that this edition's service
// installer wrote to its fixed directory. Any other state is ambiguous and
// stays the user's to uninstall first. Revisions are commits and have no
// order, so a downgrade or the same revision is accepted.
func upgradeAllowed(f installFacts, mode, label, root string) bool {
	id, name := f.version, "XDial "+label+" "+f.version+" 网卡服务版"
	if f.build != "" {
		// Accept both the old edition label and the new display name.
		// The edition is still checked against XDialBuild and the fixed path.
		id, name = f.build, "XDial "+label+" 网卡服务版"
		if f.name == "XDial" {
			name = "XDial"
		}
		if !dottedVersion(f.version) && !displayVersion(f.version) {
			return false
		}
	}
	rev, ok := strings.CutPrefix(id, mode+"-")
	if !ok || !shortRevision(rev) || f.name != name {
		return false
	}
	if !strings.EqualFold(f.location, root) || !strings.EqualFold(f.uninstall, `"`+root+`\`+installedUninstall+`"`) {
		return false
	}
	var gui, uninstall bool
	for _, e := range f.entries {
		switch {
		case strings.EqualFold(e, installedGUI):
			gui = true
		case strings.EqualFold(e, installedUninstall):
			uninstall = true
		case strings.EqualFold(e, installedGUI+upgradeBackup), strings.EqualFold(e, installedUninstall+upgradeBackup):
		default:
			return false
		}
	}
	return gui && uninstall
}

func displayVersion(s string) bool {
	name, display, ok := strings.Cut(s, " (")
	if !ok || !strings.HasSuffix(display, ")") {
		return false
	}
	_, ok = parseAppVersion(name, "1")
	return ok && validDisplay(strings.TrimSuffix(display, ")"))
}

// Older registrations and update cache names use a numeric build code.
func dottedVersion(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	_, ok := parseAppVersion(strings.Join(parts[:3], "."), parts[3])
	return ok
}

func shortRevision(s string) bool {
	if len(s) != 7 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// boundSID returns the desktop user recorded in the service command line,
// which must start with the exact prefix written at installation.
func boundSID(binaryPath, prefix string) (string, bool) {
	sid, ok := strings.CutPrefix(binaryPath, prefix)
	if !ok || !strings.HasPrefix(sid, "S-1-") {
		return "", false
	}
	for _, c := range sid {
		if (c < '0' || c > '9') && (c < 'A' || c > 'Z') && c != '-' {
			return "", false
		}
	}
	return sid, true
}

type imageProcess struct {
	pid, parent uint32
	image       string
}

// upgradeTargets lists the processes running the installed image other
// than the service. Roots are the trays. Their workers notice the parent
// exit and withdraw the session through the still running service.
func upgradeTargets(procs []imageProcess, image string, service uint32) (roots, all []uint32) {
	mine := map[uint32]bool{}
	for _, p := range procs {
		if p.pid != 0 && p.pid != service && strings.EqualFold(p.image, image) {
			mine[p.pid] = true
			all = append(all, p.pid)
		}
	}
	for _, p := range procs {
		if mine[p.pid] && !mine[p.parent] {
			roots = append(roots, p.pid)
		}
	}
	return roots, all
}
