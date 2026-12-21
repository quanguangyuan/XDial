package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"
)

func withPalette(t *testing.T, p uiPalette) {
	t.Helper()
	usePalette(p)
	t.Cleanup(func() { usePalette(lightPalette) })
}

func TestAppearanceChoice(t *testing.T) {
	for _, c := range []struct {
		choice      string
		systemLight bool
		dark        bool
	}{
		{"", true, false}, {"", false, true},
		{"system", true, false}, {"system", false, true},
		{"light", false, false}, {"dark", true, true},
		{"unknown", false, true},
	} {
		if got := useDark(c.choice, c.systemLight); got != c.dark {
			t.Fatalf("%q light=%v: %v", c.choice, c.systemLight, got)
		}
	}
	for v, label := range map[string]string{"": "系统", "system": "系统", "light": "浅色", "dark": "深色"} {
		if appearanceLabel(v) != label {
			t.Fatal(v)
		}
	}
	if paletteFor(true) != darkPalette || paletteFor(false) != lightPalette {
		t.Fatal("palette choice")
	}
}

func TestLanguageChoice(t *testing.T) {
	for _, c := range []struct {
		saved string
		id    uint16
		want  uiLang
	}{
		{"", 0x0804, langChinese}, // zh-CN
		{"", 0x0404, langChinese}, // zh-TW, like the Mac "zh" prefix
		{"", 0x0c04, langChinese}, // zh-HK
		{"", 0x0409, langEnglish}, // en-US
		{"", 0x0411, langEnglish}, // ja-JP falls back to English, as on the Mac
		{"zh-CN", 0x0409, langChinese},
		{"en", 0x0804, langEnglish},
		{"fr", 0x0804, langChinese},
	} {
		if got := resolveLanguage(c.saved, c.id); got != c.want {
			t.Fatalf("%q %04x: %v", c.saved, c.id, got)
		}
	}
	if langEnglish.code() != "en" || langChinese.code() != "zh-CN" || langEnglish.displayName() != "English" || langChinese.displayName() != "简体中文" {
		t.Fatal("Mac raw values")
	}
}

func contrast(a, b uint32) float64 {
	lum := func(c uint32) float64 {
		ch := func(v uint32) float64 {
			x := float64(v&255) / 255
			if x <= .04045 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*ch(c>>16) + .7152*ch(c>>8) + .0722*ch(c)
	}
	hi, lo := lum(a), lum(b)
	if lo > hi {
		hi, lo = lo, hi
	}
	return (hi + .05) / (lo + .05)
}

// Text and the switch knob stay readable in both appearances.
func TestPaletteContrast(t *testing.T) {
	for name, p := range map[string]uiPalette{"light": lightPalette, "dark": darkPalette} {
		withPalette(t, p)
		for _, pair := range [][2]uint32{
			{panelInk, panelPaper}, {panelInk, panelCard}, {panelInk, panelRailSelection}, {panelInk, panelHover},
			{panelMuted, panelPaper}, {panelMuted, panelRail}, {panelMuted, panelSelection}, {panelMuted, cardSurface(1)},
			{panelOnAccent, panelAccent}, {panelOnAccent, panelAccentShade}, {panelDanger, panelPaper}, {panelBadgeInk, panelBadge}, {panelAccent, panelCard},
		} {
			if r := contrast(pair[0], pair[1]); r < 4.5 {
				t.Fatalf("%s: contrast %.2f for %06x on %06x", name, r, pair[0], pair[1])
			}
		}
		if r := contrast(knobColor(true), panelAccent); r < 3 {
			t.Fatalf("%s: knob on accent %.2f", name, r)
		}
		if r := contrast(knobColor(false), panelSwitchOff); r < 1.4 {
			t.Fatalf("%s: knob on track %.2f", name, r)
		}
	}
}

// The dark set takes its anchors from the Mac XDialBrandPalette.
func TestDarkPaletteMatchesMac(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "macos", "Sources", "XDial", "XDialBrandPalette.swift"))
	if err != nil {
		t.Skip("Mac sources unavailable")
	}
	hex := map[string]uint32{}
	for _, m := range regexp.MustCompile(`static let (\w+)Hex: UInt32 = 0x([0-9A-Fa-f]{6})`).FindAllStringSubmatch(string(src), -1) {
		v, _ := strconv.ParseUint(m[2], 16, 32)
		hex[m[1]] = uint32(v)
	}
	for mac, ours := range map[string]uint32{
		"canvasDark": darkPalette.Paper, "surfaceDark": darkPalette.Rail, "elevatedDark": darkPalette.Card,
		"dividerDark": darkPalette.Edge, "textPrimaryDark": darkPalette.Ink, "textSecondaryDark": darkPalette.Muted,
		"accentDark": darkPalette.Accent, "dangerDark": darkPalette.Danger, "disabledDark": darkPalette.Disabled,
		"successDark": darkPalette.BadgeInk,
	} {
		if v, ok := hex[mac]; !ok || v != ours {
			t.Fatalf("%s: Mac %06x, Windows %06x", mac, v, ours)
		}
	}
}

func TestPaletteSwap(t *testing.T) {
	withPalette(t, darkPalette)
	if panelPaper != darkPalette.Paper || panelCard != darkPalette.Card || !panelDark || cardSurface(0) != darkPalette.Card {
		t.Fatal("dark not applied")
	}
	c := catalog{scenes: []sceneRow{{id: "s", name: "Office", defaultID: "direct"}}, active: "s"}
	p := homePanel{}
	h := p.height(c)
	s := surface{w: 360, h: h, scale: 1, pix: make([]uint32, 360*h)}
	labels := s.homeView(p, c, trayView{}, "未连接", "点按拨盘连接", "", "账号", "已保存", trafficMeter{}, time.Now())
	// Below the dial header the panel is the dark canvas, and body text is light.
	if got := s.pix[(h-4)*360+180]; got != darkPalette.Paper && got != darkPalette.Rail {
		t.Fatalf("background %06x", got)
	}
	for _, l := range labels {
		if l.label == "上网方式" && l.color != darkPalette.Ink {
			t.Fatalf("heading ink %06x", l.color)
		}
	}
	usePalette(lightPalette)
	if panelPaper != 0xf0f3f4 || panelDark || cardSurface(0) != 0xffffff {
		t.Fatal("light not restored")
	}
}

// The choices sit at the top level of startup.json, next to the startup
// switches, with the Mac raw values.
func TestUIPrefsStoredWithStartup(t *testing.T) {
	p := startupPrefs{AutoConnect: true, uiPrefs: uiPrefs{Appearance: "dark", Language: "en"}}
	b, err := json.Marshal(p)
	if err != nil || string(b) != `{"auto_connect":true,"appearance":"dark","language":"en"}` {
		t.Fatal(string(b), err)
	}
	var back startupPrefs
	if json.Unmarshal([]byte(`{"auto_connect":false,"hide_traffic":true}`), &back) != nil || back.Appearance != "" || back.Language != "" || !back.HideTraffic {
		t.Fatal("older files follow Windows", back)
	}
}
