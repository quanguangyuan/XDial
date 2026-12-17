package main

import "testing"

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
		for icon := symbolLine; icon <= symbolDown; icon++ {
			side := int(24 * u)
			s := panelTile(side, side, panelPaper)
			s.symbol(icon, 2*u, 2*u, 20*u, panelBlue, panelPaper)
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
			if s.pix[0] != panelPaper || s.pix[h/2*w+w/2] == panelPaper || (s.pix[w/2] == panelBlue) != focus {
				t.Fatal("selection or focus", focus, u)
			}
		}
	}
}
