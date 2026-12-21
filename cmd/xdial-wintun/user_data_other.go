//go:build !windows

package main

import "io/fs"

// Symbolic links are already excluded by their file mode.
func reparsePoint(fs.FileInfo) bool { return false }
