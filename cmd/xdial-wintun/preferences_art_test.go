package main

import (
	"math"
	"testing"
)

func TestPanelAccountFitsDialogUnits(t *testing.T) {
	for _, size := range [][2]int{{60, 72}, {72, 60}, {50, 51}, {75, 76}, {96, 96}} {
		w, h := size[0], size[1]
		s := panelTile(w, h, panelPaper)
		s.accountMark()
		x, y := (w-min(w, h))/2, (h-min(w, h))/2
		for _, p := range [][2]int{{x, y}, {w - x - 1, y}, {x, h - y - 1}, {w - x - 1, h - y - 1}} {
			if s.pix[p[1]*w+p[0]] != panelPaper {
				t.Fatal("cropped corner", size, p)
			}
		}
		if s.pix[h/2*w+w/2] == panelPaper {
			t.Fatal("empty badge")
		}
	}
}
func TestPanelSymbolsAndSelection(t *testing.T) {
	for _, u := range []float64{1, 1.25, 1.5, 2} {
		for icon := symbolLine; icon <= symbolUpDown; icon++ {
			side := int(24 * u)
			s := panelTile(side, side, panelPaper)
			s.symbol(icon, 2*u, 2*u, 20*u, panelAccent, panelPaper)
			count := 0
			for i, p := range s.pix {
				if p != panelPaper {
					count++
					if i%side == 0 || i%side == side-1 || i/side == 0 || i/side == side-1 {
						t.Fatal("clipped icon", icon, u)
					}
				}
			}
			if count < 18 {
				t.Fatal("empty icon", icon, u)
			}
		}
		w, h := int(480*u), int(48*u)
		for _, focus := range []bool{false, true} {
			s := panelTile(w, h, panelPaper)
			s.cardArt(settingsLines, settingsSummary{detail: "AnyConnect"}, true, focus, false, u)
			if s.pix[0] != panelPaper || s.pix[h/2*w+w/2] == panelPaper || (s.pix[w/2] == panelAccent) != focus {
				t.Fatal("selection or focus", focus, u)
			}
		}
	}
}

func TestPanelTrayPalette(t *testing.T) {
	// Check the painted interior rather than just comparing constants.
	s := panelTile(480, 48, panelPaper)
	for _, on := range []bool{true, false} {
		s.cardArt(settingsLines, settingsSummary{active: on, canToggle: true}, false, false, false, 1)
		for _, y := range []int{4, 24, 43} {
			if s.pix[y*s.w+240] != cardSurface((float64(y)+.5)/48) {
				t.Fatal("card diverged from tray")
			}
		}
		// Sample the exposed track opposite the antialiased white knob.
		track, x := uint32(panelSwitchOff), s.w-23
		if on {
			track, x = panelAccent, s.w-39
		}
		if s.pix[24*s.w+x] != track {
			t.Fatal("switch diverged from tray")
		}
	}
	s.cardArt(settingsScenes, settingsSummary{active: true}, true, false, false, 1)
	if s.pix[24*s.w+240] != panelSelection {
		t.Fatal("wrong scene selection tint")
	}
}

func TestPanelTextContrast(t *testing.T) {
	luminance := func(c uint32) float64 {
		channel := func(v uint32) float64 {
			x := float64(v&255) / 255
			if x <= .04045 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*channel(c>>16) + .7152*channel(c>>8) + .0722*channel(c)
	}
	for _, pair := range [][2]uint32{{panelMuted, panelPaper}, {panelMuted, panelRail}, {panelMuted, panelSelection}, {panelMuted, cardSurface(1)}, {panelInk, panelRailSelection}, {panelAccent, 0xffffff}, {panelHeaderStart, 0xffffff}, {panelDanger, panelPaper}} {
		if ratio := (luminance(pair[1]) + .05) / (luminance(pair[0]) + .05); ratio < 4.5 {
			t.Fatalf("contrast %.2f for %06x on %06x", ratio, pair[0], pair[1])
		}
	}
}
