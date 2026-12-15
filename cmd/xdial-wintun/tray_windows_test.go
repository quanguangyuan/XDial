//go:build windows

package main

import (
	"crypto/rand"
	"golang.org/x/sys/windows"
	"net/netip"
	"reflect"
	"runtime"
	"testing"
	"unsafe"
)

func TestTrayHandoff(t *testing.T) {
	if runtime.GOARCH == "amd64" && (unsafe.Sizeof(executeInfo{}) != 112 || unsafe.Sizeof(notifyIcon{}) != 976) {
		t.Fatal("Win32 layout mismatch", unsafe.Sizeof(executeInfo{}), unsafe.Sizeof(notifyIcon{}))
	}
	var s traySession
	defer s.close()
	id := "1-" + rand.Text()
	o := trayOptions{"C:\\Test profile\\", netip.MustParsePrefix("10.1.2.3/32"), 7, false}
	args, e := windows.DecomposeCommandLine(o.args(id))
	if e != nil || !reflect.DeepEqual(args, []string{"-tray-worker", id, "-configuration", o.dir, "-route", "10.1.2.3/32", "-uplink", "7"}) {
		t.Fatal("argument quoting")
	}
	o.rules = true
	rulesArgs, err := windows.DecomposeCommandLine(o.args(id))
	if err != nil || !reflect.DeepEqual(rulesArgs, append(args, "-tray-rules")) {
		t.Fatal("unexpected rule handoff")
	}
	if s.attach("invalid") == nil {
		t.Fatal("invalid session accepted")
	}
	if e = s.create(id); e != nil {
		t.Fatal(e)
	}
	var dup traySession
	defer dup.close()
	if dup.create(id) == nil {
		t.Fatal("existing events accepted")
	}
	signal, e := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, eventKey(id, "ready"))
	if e != nil {
		t.Fatal(e)
	}
	defer windows.CloseHandle(signal)
	if e = windows.SetEvent(signal); e != nil {
		t.Fatal(e)
	}
	if r, e := windows.WaitForSingleObject(s.ready, 0); e != nil || r != windows.WAIT_OBJECT_0 {
		t.Fatal("missing ready signal")
	}
	if r, e := windows.WaitForSingleObject(s.stop, 0); e != nil || r != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("spurious stop")
	}
}
func TestTrayBounds(t *testing.T) {
	area := paintRect{-1920, 0, 0, 1040}
	for _, icon := range []paintRect{{-45, 1040, -10, 1080}, {-1890, -40, -1860, 0}, {-1960, 100, -1920, 140}, {0, 1010, 40, 1040}} {
		p := positionPanel(icon, area, panelWidth, panelHeight, 7)
		if p.left < area.left || p.top < area.top || p.right > area.right || p.bottom > area.bottom {
			t.Fatal("panel off monitor")
		}
	}
}

func TestTrayPreviewIsOffline(t *testing.T) {
	defer func() { tray.trayView = trayView{} }()
	if !previewOnly() {
		t.Fatal("preview not isolated")
	}
	toggleConnection()
	if title, _ := trayLabels(); title != "连接态预览" || tray.session != (traySession{}) {
		t.Fatal("preview opened a session")
	}
	toggleConnection()
	if title, _ := trayLabels(); title != "离线预览" {
		t.Fatal("preview failed to reset")
	}
	if tray.session.launch(0, trayOptions{}) != errCancelled {
		t.Fatal("invalid handoff accepted")
	}
}

func TestTrayEditPreview(t *testing.T) {
	defer func() { tray.catalog = catalog{}; tray.sample = ""; tray.trayView = trayView{} }()
	var e error
	tray.sample, e = sampleLibrary()
	if e != nil {
		t.Fatal(e)
	}
	tray.catalog, e = projectLibrary(tray.sample)
	if e != nil {
		t.Fatal(e)
	}
	if e = applyChange(catalogEdit{op: "select", id: "direct-scene"}); e != nil || tray.catalog.active != "direct-scene" || tray.session != (traySession{}) {
		t.Fatal("preview switch", e)
	}
	before := len(tray.catalog.lines)
	if e = applyChange(catalogEdit{op: "vpn", name: "Offline", server: "local.example.invalid", enabled: true}); e != nil || len(tray.catalog.lines) != before+1 || !previewOnly() {
		t.Fatal("offline editor", e)
	}
	added := tray.catalog.lines[before]
	if added.name != "Offline" || added.server != "local.example.invalid" || !added.usable() {
		t.Fatal("unexpected new line")
	}
	if e = applyChange(catalogEdit{op: "group", name: "Preview"}); e != nil || len(tray.catalog.groups) != 1 {
		t.Fatal("preview group", e)
	}
	id := tray.catalog.groups[0].id
	for _, change := range []catalogEdit{
		{op: "addMember", id: id, lineID: "sample-a"},
		{op: "addMember", id: id, lineID: "sample-b"},
		{op: "chooseMember", id: id},
		{op: "addBinding", id: "office", ruleID: "hosts", lineID: id},
	} {
		if e = applyChange(change); e != nil {
			t.Fatal(change.op, e)
		}
	}
	rows := tray.catalog.mappings["office"].bindings
	if !tray.catalog.groups[0].automatic || len(rows) != 2 || rows[1].line != id || rows[1].rule != "hosts" || tray.catalog.active != "direct-scene" || !previewOnly() || tray.session != (traySession{}) {
		t.Fatal("preview mapping or isolation")
	}

}
