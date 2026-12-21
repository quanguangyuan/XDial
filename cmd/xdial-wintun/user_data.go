package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Exit codes of the optional data removal at uninstall, shared with the
// installers. Any other non-zero code keeps the earlier meaning.
const (
	dataKept   = 45 // The program part succeeded; the data stays, or only part of it was removed.
	dataInUse  = 46 // A tray is running. Nothing was changed.
	dataFolder = "XDial-Wintun"
	// Every tray build holds this session mutex while it runs.
	trayMutexName = "Local\\XDialWintunTray-v1"
	// Directory depth below the edition folder that removal will enter.
	maxDataDepth = 16
)

var errDataRoot = errors.New("data directory is not a plain folder")

// editionFolder is the per-edition directory name below dataFolder.
func editionFolder() string {
	if employeeProfile != "" {
		return "employee"
	}
	return "public"
}

// editionDataDir returns the only directory data removal may delete: the
// edition folder below the user's Local AppData.
func editionDataDir(localAppData, folder string) (string, error) {
	if folder != "public" && folder != "employee" {
		return "", errDataRoot
	}
	if localAppData == "" || !filepath.IsAbs(localAppData) || filepath.Clean(localAppData) != localAppData || filepath.Dir(localAppData) == localAppData {
		return "", errDataRoot
	}
	return filepath.Join(localAppData, dataFolder, folder), nil
}

// plainDir is a real directory: not a symbolic link, junction or other
// reparse point. Removal only descends into plain directories.
func plainDir(fi fs.FileInfo) bool {
	return fi.Mode().Type() == fs.ModeDir && !reparsePoint(fi)
}

// removeEditionData deletes this edition's library, startup settings and
// saved accounts. It never follows a link: a linked entry is removed itself
// and its target is left alone. The shared XDial-Wintun folder and the other
// edition are kept. A missing folder is not an error.
func removeEditionData(localAppData, folder string) error {
	root, err := editionDataDir(localAppData, folder)
	if err != nil {
		return err
	}
	for _, dir := range []string{filepath.Dir(root), root} {
		fi, err := os.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !plainDir(fi) {
			return errDataRoot
		}
	}
	if err := removeInside(root, 0); err != nil {
		return err
	}
	return os.Remove(root)
}

// removeInside empties dir and reports the first failure after trying all
// entries.
func removeInside(dir string, depth int) error {
	if depth > maxDataDepth {
		return errDataRoot
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var first error
	keep := func(e error) {
		if first == nil {
			first = e
		}
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		fi, err := os.Lstat(path)
		if err != nil {
			keep(err)
			continue
		}
		if plainDir(fi) {
			if err := removeInside(path, depth+1); err != nil {
				keep(err)
				continue
			}
		}
		// For a link or junction this removes the entry, not its target.
		if err := os.Remove(path); err != nil {
			keep(err)
		}
	}
	return first
}
