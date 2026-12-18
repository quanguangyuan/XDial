//go:build !windows

package main

import (
	"fmt"
	"os"
)

func main() { fmt.Fprintln(os.Stderr, "XDial Wintun requires Windows"); os.Exit(1) }
