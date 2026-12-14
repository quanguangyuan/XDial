package main

import "testing"

func TestPanelPlacement(t *testing.T) {
	for _, tc := range []struct {
		name             string
		icon, work, want paintRect
		dpi              int32
	}{
		{"bottom", paintRect{480, 700, 520, 730}, paintRect{0, 0, 1000, 700}, paintRect{320, 393, 680, 693}, 96},
		{"left-monitor", paintRect{-35, 700, -1, 750}, paintRect{-1000, 0, 0, 700}, paintRect{-540, 239, 0, 689}, 144},
		{"top", paintRect{0, 0, 40, 40}, paintRect{0, 40, 900, 800}, paintRect{0, 47, 360, 347}, 96},
		{"right", paintRect{900, 400, 940, 440}, paintRect{0, 0, 900, 800}, paintRect{533, 270, 893, 570}, 96},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := positionPanel(tc.icon, tc.work, scaled(360, tc.dpi), scaled(300, tc.dpi), scaled(7, tc.dpi))
			if got != tc.want {
				t.Fatalf("got %+v want %+v", got, tc.want)
			}
		})
	}
}
