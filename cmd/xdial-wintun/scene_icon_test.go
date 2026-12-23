package main

import (
	"strings"
	"testing"
)

// The same expectations as macos/Tests/ScenarioIconCatalogTests.swift.
func TestSceneIconCatalogMatchesMac(t *testing.T) {
	ids, glyphs := map[string]bool{}, map[rune]bool{}
	for _, v := range sceneIcons {
		if ids[v.id] || glyphs[v.glyph] || v.emoji == "" || v.name == "" || !iconGlyph(string(v.glyph)) {
			t.Fatalf("catalog entry %q is not unique or complete", v.id)
		}
		ids[v.id], glyphs[v.glyph] = true, true
	}
	if len(sceneIcons) < 20 || fallbackSceneIcon().id != "general" {
		t.Fatal("catalog differs from the Mac catalog")
	}
	for _, c := range []struct {
		name  string
		ssids []string
		want  string
	}{
		{"酒店", []string{"Office"}, "hotel"},
		{"全局 VPN", nil, "global"},
		{"临时", []string{"Airport_Free_WiFi"}, "travel"},
		{"临时", []string{"Hotel_Guest"}, "hotel"},
		{"临时", []string{"Campus_Guest"}, "campus"},
		{"临时", []string{"XDial-VPN"}, "general"},
		{"公司", nil, "office"},
		{"Ｈｏｍｅ", nil, "home"},
		{"Café Wi-Fi", nil, "cafe"},
		{"", nil, "general"},
	} {
		if got := automaticSceneIcon(c.name, c.ssids).id; got != c.want {
			t.Fatalf("%q %v: got %s, want %s", c.name, c.ssids, got, c.want)
		}
	}
	if resolvedSceneIcon("office", "酒店", nil).id != "office" || resolvedSceneIcon("future-icon", "酒店", nil).id != "general" || resolvedSceneIcon("", "酒店", nil).id != "hotel" {
		t.Fatal("manual key must win and unknown keys must fall back stably")
	}
}

func TestSceneIconChoicesKeepUnknownKey(t *testing.T) {
	choices, keys, selected := sceneIconChoices(sceneRow{name: "酒店", autoIcon: "hotel"})
	if selected != 0 || keys[0] != "" || !strings.Contains(choices[0], "自动匹配 · 酒店") || len(keys) != len(sceneIcons)+1 {
		t.Fatal("automatic choice must come first")
	}
	if _, set := sceneIconEdit(sceneRow{}, keys, selected); set {
		t.Fatal("an unchanged choice must not write the field")
	}
	if key, set := sceneIconEdit(sceneRow{}, keys, 3); !set || key != "office" {
		t.Fatal("a new choice must save its key")
	}
	choices, keys, selected = sceneIconChoices(sceneRow{icon: "future-icon"})
	if keys[selected] != "future-icon" || !strings.Contains(choices[selected], "保留") {
		t.Fatal("an unknown saved key must be kept as its own choice")
	}
	if _, set := sceneIconEdit(sceneRow{icon: "future-icon"}, keys, selected); set {
		t.Fatal("keeping an unknown key must not rewrite it")
	}
	if key, set := sceneIconEdit(sceneRow{icon: "future-icon"}, keys, 0); !set || key != "" {
		t.Fatal("choosing automatic must clear the key")
	}
}

func TestEditSceneIconUsesMacField(t *testing.T) {
	lib := editTestApply(t, editFixture, catalogEdit{op: "scene", id: "a", name: "A", lineID: "direct", iconSet: true, icon: "hotel"})
	if s := editTestProfile(t, lib).Scenarios[0]; s.Icon != "hotel" || !strings.Contains(lib, `"icon":"hotel"`) {
		t.Fatal("icon not stored in the Mac field")
	}
	editTestPreserved(t, lib)
	c, err := projectLibrary(lib)
	if err != nil || c.scene("a").sceneIcon().id != "hotel" || c.scene("b").sceneIcon().id != "general" {
		t.Fatal("projection must resolve saved and unknown keys")
	}
	lib = editTestApply(t, lib, catalogEdit{op: "scene", id: "a", name: "A", lineID: "direct", iconSet: true})
	if editTestProfile(t, lib).Scenarios[0].Icon != "" {
		t.Fatal("automatic must remove the field")
	}
	// Renaming without touching the icon keeps an unknown key from a newer client.
	lib = editTestApply(t, editFixture, catalogEdit{op: "scene", id: "b", name: "B2", lineID: "direct"})
	if editTestProfile(t, lib).Scenarios[1].Icon != "test" {
		t.Fatal("unrelated edit rewrote the icon")
	}
	editTestReject(t, editFixture, catalogEdit{op: "scene", id: "a", name: "A", lineID: "direct", iconSet: true, icon: "not-in-catalog"})
	// A new scene can pick its icon at creation.
	lib = editTestApply(t, editFixture, catalogEdit{op: "scene", name: "Trip", lineID: "direct", iconSet: true, icon: "travel"})
	p := editTestProfile(t, lib)
	if p.Scenarios[len(p.Scenarios)-1].Icon != "travel" {
		t.Fatal("new scene lost its icon")
	}
}
