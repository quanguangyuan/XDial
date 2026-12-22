package main

import (
	"runtime"
	"testing"
	"unsafe"
)

// sizeof(OPENFILENAMEW) from commdlg.h. A wrong size makes the dialog fail.
func TestOpenFileNameLayout(t *testing.T) {
	want := map[string]uintptr{"amd64": 152, "arm64": 152, "386": 88}[runtime.GOARCH]
	if got := unsafe.Sizeof(openFileName{}); want == 0 || got != want {
		t.Fatalf("OPENFILENAMEW size %d, want %d", got, want)
	}
	if off := unsafe.Offsetof(openFileName{}.flags); runtime.GOARCH == "amd64" && off != 96 {
		t.Fatalf("Flags offset %d", off)
	}
}
