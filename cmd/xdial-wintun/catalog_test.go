package main

import (
	"errors"
	"fmt"
	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/windowsdesktop"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogRoundTrip(t *testing.T) {
	dir := t.TempDir()
	keys := &windowsdesktop.MemoryKeys{}
	store, err := windowsdesktop.LoadOrCreate(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := sampleLibrary()
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Save(lib); err != nil {
		t.Fatal(err)
	}
	c, err := projectLibrary(lib)
	if err != nil || len(c.scenes) != 2 || !c.selected().usable() || c.line("example-vpn").refs != 1 {
		t.Fatal("invalid tray catalog", err)
	}
	original := c
	change := catalogEdit{op: "select", id: "direct-scene"}
	for _, p := range []trayPhase{trayStarting, trayOnline, trayStopping, trayUnverified} {
		if _, e := c.commit(store, change, trayView{phase: p}); !errors.Is(e, errLocked) {
			t.Fatal("busy edit")
		}
	}
	other, e := windowsdesktop.Load(dir, keys)
	if e != nil {
		t.Fatal(e)
	}
	c, e = c.commit(store, change, trayView{})
	if e != nil || c.selected().usable() || c.active != "direct-scene" {
		t.Fatal("selection did not persist", e)
	}
	if _, e = original.commit(other, change, trayView{}); !errors.Is(e, errChanged) {
		t.Fatal("lost update not rejected", e)
	}
	if _, e = original.commit(store, change, trayView{}); !errors.Is(e, errChanged) {
		t.Fatal("stale panel wrote new library")
	}
	if original.signalID("test") == c.signalID("test") {
		t.Fatal("worker would accept stale selection")
	}
	c, e = c.commit(store, catalogEdit{op: "vpn", name: "Second", server: "vpn2.example.invalid:8443", enabled: true}, trayView{})
	if e != nil {
		t.Fatal(e)
	}
	id := c.lines[len(c.lines)-1].id
	c, e = c.commit(store, catalogEdit{op: "scene", name: "Office 2", lineID: id}, trayView{})
	if e != nil || c.selected().id != id {
		t.Fatal("new scene must select its own line", e)
	}
	fresh, e := windowsdesktop.Load(dir, keys)
	if e != nil {
		t.Fatal(e)
	}
	text, _ := fresh.Text()
	got, e := projectLibrary(text)
	if e != nil || got.selected().name != "Second" || got.scene(got.active).name != "Office 2" {
		t.Fatal("reopen failed", e)
	}
	if _, e = got.commit(fresh, catalogEdit{op: "removeVPN", id: id}, trayView{}); e == nil {
		t.Fatal("referenced line deleted")
	}
	data, e := os.ReadFile(filepath.Join(dir, windowsdesktop.LibraryFileName))
	if e != nil || strings.Contains(string(data), "vpn2.example.invalid") {
		t.Fatal("missing or unsealed library")
	}
}
func TestCatalogNoAccountFields(t *testing.T) {
	lib, _ := sampleLibrary()
	lib = strings.Replace(lib, "\"vpn_server\"", "\"vpn_username\":\"synthetic-user\",\"vpn_password\":\"synthetic-secret\",\"vpn_server\"", 1)
	c, e := projectLibrary(lib)
	if e != nil || !c.selected().protected || strings.Contains(fmt.Sprint(c), "synthetic-") {
		t.Fatal("unsafe account projection")
	}
	if strings.Contains(c.signalID("sample"), "vpn.") || c.signalID("sample") == c.signalID("other") {
		t.Fatal("invalid signal binding")
	}
}

func TestLocalImportPreview(t *testing.T) {
	lib, e := sampleLibrary()
	if e != nil {
		t.Fatal(e)
	}
	c, _ := projectLibrary(lib)
	doc := "{\"lines\":[{\"id\":\"v\",\"name\":\"Lab\",\"enabled\":true,\"type\":\"vpn\",\"vpn_server\":\"test.example.invalid\"}],\"scenarios\":[{\"id\":\"work\",\"name\":\"Lab\",\"default_line_id\":\"v\"}],\"active_scenario_id\":\"work\"}"
	preview, summary, e := previewLocal(lib, "Lab", []byte(doc))
	if e != nil || summary.Scenarios != 1 || summary.Lines < 1 {
		t.Fatal("preview", e, summary)
	}
	next, e := config.CommitProfileLibraryPreview(lib, preview)
	if e != nil {
		t.Fatal("commit")
	}
	after, e := projectLibrary(next)
	if e != nil || len(after.scenes) != len(c.scenes)+1 || after.active != c.active {
		t.Fatal("import changed selection", e)
	}
	if _, e = config.CommitProfileLibraryPreview(next, preview); e == nil {
		t.Fatal("stale preview accepted")
	}
	bad := strings.Replace(doc, "\"vpn_server\"", "\"vpn_password\":\"fixture-only\",\"vpn_server\"", 1)
	if _, _, e = previewLocal(lib, "Lab", []byte(bad)); e == nil || strings.Contains(e.Error(), "fixture-only") {
		t.Fatal("sensitive preview")
	}
}

func TestLineBrowserSceneReopen(t *testing.T) {
	lib := strings.Replace(routeFixture(t), `"profiles":[`, `"profiles":[`+editRemote+",", 1)
	dir := t.TempDir()
	keys := &windowsdesktop.MemoryKeys{}
	store, err := windowsdesktop.LoadOrCreate(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Save(lib); err != nil {
		t.Fatal(err)
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"free", "direct", "g", "sub"} {
		l := c.line(id)
		if !l.canStartScene() {
			t.Fatal(id)
		}
		e := catalogEdit{op: "scene", lineID: id, keepSelection: true, name: "Scene " + id}
		if _, ok := c.vpnPreview(e); !ok {
			t.Fatal("missing preview", id)
		}
		updated, err := c.commit(store, e, trayView{})
		if err != nil {
			t.Fatal(id, err)
		}
		store, err = windowsdesktop.Load(dir, keys)
		if err != nil {
			t.Fatal(err)
		}
		out, err := store.Text()
		if err != nil {
			t.Fatal(err)
		}
		after, err := projectLibrary(out)
		if err != nil || after.revision != updated.revision || after.active != c.active || !after.automatic || len(after.scenes) != len(c.scenes)+1 || after.line(id).refs != l.refs+1 || after.scenes[len(after.scenes)-1].defaultID != id || after.line(id).remote != l.remote {
			t.Fatal("reopen mismatch", id, err)
		}
		c = after
	}
	if c.line("off").canStartScene() || c.line("missing").canStartScene() {
		t.Fatal("invalid seed")
	}
}

func TestLocalImportReview(t *testing.T) {
	lib, err := sampleLibrary()
	if err != nil {
		t.Fatal(err)
	}
	before, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	doc := []byte(`{"lines":[{"id":"v","name":"Hidden","enabled":true,"type":"vpn","vpn_server":"hidden.example.invalid"}],"scenarios":[{"id":"work","name":"Hidden","default_line_id":"v"}],"active_scenario_id":"work"}`)
	for _, mode := range []string{"save", "cancel", "phase", "conflict"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			keys := &windowsdesktop.MemoryKeys{}
			store, err := windowsdesktop.LoadOrCreate(dir, keys)
			if err != nil || store.Save(lib) != nil {
				t.Fatal("create")
			}
			current := true
			reviews := 0
			expected := lib
			after, err := before.reviewLocalImport(store, "Lab", doc, func() bool { return current }, func(body string) bool {
				reviews++
				for _, want := range []string{"新增本地来源 · Lab", fmt.Sprintf("场景 %d → %d", len(before.scenes), len(before.scenes)+1), "规则集", "映射", "当前场景　保持不变", "单目标 VPN　保持不变", "自动选择", "编辑来源将切换"} {
					if !strings.Contains(body, want) {
						t.Fatal(body)
					}
				}
				if strings.Contains(strings.ToLower(body), "hidden") || strings.Contains(body, ".invalid") {
					t.Fatal("private document leaked")
				}
				other, e := windowsdesktop.Load(dir, keys)
				if e != nil {
					t.Fatal(e)
				}
				text, e := other.Text()
				if e != nil || text != lib {
					t.Fatal("written before confirmation")
				}
				if mode == "phase" {
					current = false
				}
				if mode == "conflict" {
					expected = routeFixture(t)
					if other.Save(expected) != nil {
						t.Fatal("concurrent save")
					}
				}
				return mode != "cancel"
			})
			if reviews != 1 || (mode == "conflict" || mode == "phase") != errors.Is(err, errChanged) {
				t.Fatal(reviews, err)
			}
			reopened, e := windowsdesktop.Load(dir, keys)
			if e != nil {
				t.Fatal(e)
			}
			text, e := reopened.Text()
			if e != nil {
				t.Fatal(e)
			}
			if mode == "save" {
				if err != nil || after.editor != "Lab" || after.active != before.active || len(after.scenes) != len(before.scenes)+1 || after.checkSnapshot(text) != nil {
					t.Fatal("saved candidate mismatch", err)
				}
			} else if text != expected || after.revision != before.revision {
				t.Fatal("unexpected replacement")
			}
		})
	}
}

func TestCatalogSourceSelection(t *testing.T) {
	lib := strings.Replace(routeFixture(t), `"profiles":[`, `"profiles":[`+strings.Replace(editRemote, `"id":"remote"`, `"id":"remote","name":"Local"`, 1)+",", 1)
	before, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	rows := before.sourceChoices()
	if len(rows) != 2 || rows[0].ordinal != 1 || !strings.Contains(rows[0].label, "订阅") || strings.Contains(fmt.Sprint(rows), "SENSITIVE") || len(filterNumberedRows(rows, "#2 local", nil, false)) != 1 {
		t.Fatal("invalid source summary")
	}
	dir := t.TempDir()
	keys := &windowsdesktop.MemoryKeys{}
	s, err := windowsdesktop.LoadOrCreate(dir, keys)
	if err != nil || s.Save(lib) != nil {
		t.Fatal("create")
	}
	change := catalogEdit{op: "selectSource", id: "remote", index: 0}
	for _, bad := range []catalogEdit{{op: "selectSource", id: "remote", index: 1}, {op: "selectSource", id: "local", index: 1}, {op: "selectSource", id: "missing"}} {
		editTestReject(t, lib, bad)
	}
	if _, err := before.commit(s, change, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal("online edit")
	}
	after, err := before.commit(s, change, trayView{})
	if err != nil || !after.remoteEditor || after.editorID != "remote" || after.active != before.active || after.automatic != before.automatic {
		t.Fatal("editor switch", err)
	}
	reopened, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	text, err := reopened.Text()
	if err != nil || after.checkSnapshot(text) != nil {
		t.Fatal("reopen")
	}
	editTestPreserved(t, text)
	editTestReject(t, text, catalogEdit{op: "vpn", name: "Test", server: "test.invalid", enabled: true})
	if _, err := before.commit(reopened, change, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal("stale edit")
	}
	restored, err := after.commit(reopened, catalogEdit{op: "selectSource", id: "local", index: 1}, trayView{})
	if err != nil || restored.remoteEditor || restored.editorID != "local" || restored.active != before.active || restored.automatic != before.automatic {
		t.Fatal("restore", err)
	}
}
