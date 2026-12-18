package main

import (
	"strings"
	"testing"
)

func TestVPNFieldsReferences(t *testing.T) {
	lib := strings.Replace(editFixture, "\"profiles\":[", "\"profiles\":["+editRemote+",", 1)
	lib = strings.Replace(lib, "\"line_id\":\"other\"", "\"line_id\":\"free\"", 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	l := c.line("free")
	fields := l.vpnFields(2, c.lineUses[l.id])
	if len(fields) != 5 || !fields[2].ReadOnly || fields[2].Selected != 0 || !fields[4].ReadOnly || !fields[4].Multiline || !strings.Contains(fields[4].Label, "2 处") || !strings.Contains(fields[4].Label, "查看引用") {
		t.Fatal("missing protection or count")
	}
	body := fields[4].Value
	if !strings.Contains(body, "映射 1") || !strings.Contains(body, "订阅 1") || strings.Contains(body, ".invalid") || strings.Contains(body, "SENSITIVE") {
		t.Fatal("wrong reference labels")
	}
	e := catalogEdit{op: "vpn", id: l.id}
	fields[0].Value = "Rename"
	if !l.readVPNFields(&e, fields) || !e.enabled {
		t.Fatal("rename lost enabled state")
	}
	out := editTestApply(t, lib, e)
	if after, err := projectLibrary(out); err != nil || after.line(l.id).refs != 2 || after.line(l.id).name != "Rename" {
		t.Fatal("references changed")
	}
	for _, i := range []int{-1, 1, 2} {
		fields[2].Selected = i
		if l.readVPNFields(&e, fields) {
			t.Fatal("accepted invalid status")
		}
	}
	e.enabled = false
	editTestReject(t, lib, e)
	l.refs = 6
	uses := make([]lineUse, 6)
	for i := range uses {
		uses[i].label = strings.Repeat("名", 80)
	}
	if got := l.vpnFields(2, uses)[4].Value; strings.Count(got, "…") != 4 || !strings.HasSuffix(got, "另有 2 处") {
		t.Fatal("unbounded reference preview")
	}
}

func TestVPNFieldsDisabledReference(t *testing.T) {
	lib := strings.Replace(editFixture, "\"line_id\":\"other\"", "\"line_id\":\"off\"", 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	l := c.line("off")
	fields := l.vpnFields(3, c.lineUses[l.id])
	if l.refs != 1 || !fields[1].ReadOnly || fields[2].ReadOnly || fields[2].Selected != 1 {
		t.Fatal("wrong disabled state")
	}
	e := catalogEdit{op: "vpn", id: l.id}
	fields[0].Value = "Still off"
	if !l.readVPNFields(&e, fields) || e.enabled {
		t.Fatal("implicit activation")
	}
	lib = editTestApply(t, lib, e)
	after := editTestProfile(t, lib)
	if got := after.FindLine(l.id); got.Enabled || got.Name != e.name || got.VPNServer != l.server || after.Scenarios[1].Bindings[0].LineID != l.id {
		t.Fatal("unsafe rename")
	}
	editTestReject(t, lib, catalogEdit{op: "removeVPN", id: l.id, server: l.server})
	fields[1].Value = "new.invalid"
	if l.readVPNFields(&e, fields) {
		t.Fatal("accepted edited read-only server")
	}
	e.server = "new.invalid"
	editTestReject(t, lib, e)
	fields[1].Value = l.server
	fields[2].Selected = 0
	if !l.readVPNFields(&e, fields) || !e.enabled {
		t.Fatal("blocked explicit enable")
	}
	lib = editTestApply(t, lib, e)
	e.enabled = false
	editTestReject(t, lib, e)
}

func TestVPNFieldsUnreferenced(t *testing.T) {
	for _, l := range []lineRow{{}, {id: "x", enabled: true}, {id: "x", protected: true, server: "example.invalid"}} {
		fields := l.vpnFields(1, nil)
		if fields[2].ReadOnly || fields[1].ReadOnly != l.protected || (l.id == "" && (len(fields) != 3 || fields[2].Selected != 0)) {
			t.Fatal("unexpected field lock or default")
		}
		fields[2].Selected = 1
		var e catalogEdit
		if !l.readVPNFields(&e, fields) || e.enabled {
			t.Fatal("unused line cannot be disabled")
		}
		fields[1].Value = "new.invalid"
		if l.readVPNFields(&e, fields) == l.protected {
			t.Fatal("wrong account protection")
		}
	}
}
