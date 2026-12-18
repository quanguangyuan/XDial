package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/windowsdesktop"
)

func timingEdit(interval string, action int, address string) catalogEdit {
	return catalogEdit{op: "groupTiming", id: "g", timing: groupTiming{interval: interval, action: action, address: address}}
}

func TestRouteTimingBounds(t *testing.T) {
	for _, v := range []string{"", "30s", "1m30s", "3m", "1800s", "30m"} {
		if !validTestInterval(v) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"0", "-2s", "3", "31m", "30m1s", "garbage"} {
		if validTestInterval(v) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"https://probe.invalid/test", "http://[2001:db8::1]:8080/check", "http://example.invalid:80/"} {
		if !validTestURL(v) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"", "ftp://example.invalid", "https://user@example.invalid", "http://", "//example.invalid", "https://:80/path", "http://example.invalid:65536", "http://example.invalid:0", "http://example.invalid/a b", "http://example.invalid/#fragment"} {
		if validTestURL(v) {
			t.Fatal("invalid URL accepted")
		}
	}
	lib := routeFixture(t)
	for _, e := range []catalogEdit{timingEdit("3m", replaceTestURL, ""), timingEdit("4m", keepTestURL, "SENSITIVE"), timingEdit("", resetTestURL, "SENSITIVE"), timingEdit("SENSITIVE", resetTestURL, ""), timingEdit("2m", -1, "")} {
		if out, err := editLibrary(lib, e); err == nil || out != "" || strings.Contains(err.Error(), "SENSITIVE") {
			t.Fatal("invalid draft saved or exposed")
		}
	}
}

func TestRouteTimingCommit(t *testing.T) {
	lib := routeFixture(t)
	c, err := projectLibrary(lib)
	if err != nil || !c.groups[0].customURL || strings.Contains(fmt.Sprint(c), "SENSITIVE") {
		t.Fatal("unsafe projection")
	}
	dir := t.TempDir()
	keys := &windowsdesktop.MemoryKeys{}
	store, err := windowsdesktop.LoadOrCreate(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Save(lib); err != nil {
		t.Fatal(err)
	}
	e := timingEdit(" 4m ", keepTestURL, "")
	if _, err = c.commit(store, e, trayView{phase: trayOnline}); !errors.Is(err, errLocked) {
		t.Fatal("online edit")
	}
	updated, err := c.commit(store, e, trayView{})
	if err != nil || updated.groups[0].interval != "4m" {
		t.Fatal("interval not saved", err)
	}
	if _, err = c.commit(store, e, trayView{}); !errors.Is(err, errChanged) {
		t.Fatal("stale edit")
	}
	fresh, err := windowsdesktop.Load(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	lib, err = fresh.Text()
	if err != nil {
		t.Fatal(err)
	}
	p := editTestProfile(t, lib)
	g := p.FindLine("g")
	if g.GroupURL != "https://test.invalid/SENSITIVE" || g.GroupInterval != "4m" || g.Type != config.LineTypeSelector {
		t.Fatal("lost settings on reopen")
	}
	const url = "https://probe.invalid/check"
	lib = editTestApply(t, lib, timingEdit("90s", replaceTestURL, url))
	lib = editTestApply(t, lib, catalogEdit{op: "chooseMember", id: "g"})
	p = editTestProfile(t, lib)
	found := false
	for _, ob := range config.GroupLineOutbounds(p, "g") {
		if ob["type"] == "urltest" {
			found = ob["url"] == url && ob["interval"] == "90s"
		}
	}
	if !found {
		t.Fatal("shared URLTest output missing settings")
	}
	lib = editTestApply(t, lib, timingEdit("", resetTestURL, ""))
	g = editTestProfile(t, lib).FindLine("g")
	if g.GroupURL != "" || g.GroupInterval != "" || g.Type != config.LineTypeURLTest || !strings.Contains(lib, "9007199254740993") {
		t.Fatal("reset")
	}
	editTestPreserved(t, lib)
}
