package main

// RGB colors shared by the tray, settings and account editors. Selection
// identifies a choice, not connection success. Keep green for live status.
const (
	panelPaper         = 0xf0f3f4
	panelRail          = 0xe6ebed
	panelInk           = 0x18252b
	panelMuted         = 0x536b76
	panelAccent        = 0x385e6d
	panelEdge          = 0xd9e0e3
	panelChip          = 0xe4ecee
	panelSwitchOff     = 0xc7ced1
	panelHeaderStart   = 0x304e57
	panelHeaderEnd     = 0x1b2932
	panelSelection     = 0xe3ebee
	panelSelectionEdge = 0x9fb5be
	panelRailSelection = 0xd2dfe3
	panelDanger        = 0x884139
)

func cardSurface(t float64) uint32   { return blend(0xffffff, 0xf6f8f9, t) }
func headerSurface(t float64) uint32 { return blend(panelHeaderStart, panelHeaderEnd, t) }
