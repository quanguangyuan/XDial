package main

import (
	"runtime"
	"testing"
	"unicode/utf16"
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

func TestJSONFileFilter(t *testing.T) {
	if got := string(utf16.Decode(jsonFileFilter())); got != "JSON 配置 (*.json)\x00*.json\x00\x00" {
		t.Fatalf("filter = %q", got)
	}
}
