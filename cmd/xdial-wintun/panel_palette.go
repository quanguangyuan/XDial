package main

// RGB colors shared by the tray, settings and account editors. Selection
// identifies a choice, not connection success. Keep green for live status.
//
// The light set is the established Windows look. The dark set takes the Mac
// XDialBrandPalette dark values (canvas, surface, elevated, divider, text,
// disabled, accent, success and danger) so both apps read as one product.
// The dial header is a dark element in both sets, like the Mac popover, so
// its white text and status tints stay fixed.
type uiPalette struct {
	Paper, Rail, Ink, Muted, Accent, Edge, Chip, SwitchOff uint32
	HeaderStart, HeaderEnd                                 uint32
	Selection, SelectionEdge, RailSelection, Danger        uint32
	Card, CardShade, Hover, HoverEdge                      uint32 // card fill, its gradient end and the hover state
	Disabled, Cue                                          uint32 // dimmed button text, empty-field hint
	Frame, Separator, Divider, ToolRing, ToolInk           uint32 // tray outline, footer rules, toolbar buttons
	Badge, BadgeInk, Knob, OnAccent                        uint32 // online badge, switch knob, text on Accent
	AccentShade, AccentFocus                               uint32 // primary button gradient end and focus ring
	Success, Warning                                       uint32 // Mac XDialBrandPalette status tints
}

// The dial header is dark in both sets, so it always takes the Mac dark
// status values: connected, some lines failing, all lines failing.
const (
	heroSuccess = 0x91ad98
	heroWarning = 0xd0a562
	heroDanger  = 0xd98c7d
)

var lightPalette = uiPalette{
	Paper: 0xf0f3f4, Rail: 0xe6ebed, Ink: 0x18252b, Muted: 0x536b76, Accent: 0x385e6d,
	Edge: 0xd9e0e3, Chip: 0xe4ecee, SwitchOff: 0xc7ced1,
	HeaderStart: 0x304e57, HeaderEnd: 0x1b2932,
	Selection: 0xe3ebee, SelectionEdge: 0x9fb5be, RailSelection: 0xd2dfe3, Danger: 0x884139,
	Card: 0xffffff, CardShade: 0xf6f8f9, Hover: 0xf2f6f7, HoverEdge: 0xc5d3d8,
	Disabled: 0x85969d, Cue: 0x8a9aa1,
	Frame: 0xcbd3d6, Separator: 0xdbe1e4, Divider: 0xc9d2d6, ToolRing: 0xdce2e3, ToolInk: 0x396369,
	Badge: 0xdde7e2, BadgeInk: 0x37634d, Knob: 0xffffff, OnAccent: 0xffffff,
	AccentShade: 0x304e57, AccentFocus: 0x1b2932,
	Success: 0x3d5d46, Warning: 0x79551f,
}

// Mac dark values: canvas 1B1E20, surface 23272A, elevated 2B3033,
// divider 454C50, text EDF0F1 / ADB4B8, disabled 747C80, accent A2B3BC,
// success 91AD98 and danger D98C7D. The remaining tones sit between them.
var darkPalette = uiPalette{
	Paper: 0x1b1e20, Rail: 0x23272a, Ink: 0xedf0f1, Muted: 0xadb4b8, Accent: 0xa2b3bc,
	Edge: 0x454c50, Chip: 0x353b3f, SwitchOff: 0x5b6469,
	HeaderStart: 0x2c4851, HeaderEnd: 0x172329,
	Selection: 0x343c40, SelectionEdge: 0x6e7f87, RailSelection: 0x363e43, Danger: 0xd98c7d,
	Card: 0x2b3033, CardShade: 0x272b2e, Hover: 0x323a3e, HoverEdge: 0x5a676d,
	Disabled: 0x747c80, Cue: 0x7d878c,
	Frame: 0x3a4145, Separator: 0x30363a, Divider: 0x454c50, ToolRing: 0x3a4145, ToolInk: 0xa2b3bc,
	Badge: 0x2b3a30, BadgeInk: 0x91ad98, Knob: 0xedf0f1, OnAccent: 0x15191b,
	AccentShade: 0x8fa2ab, AccentFocus: 0xedf0f1,
	Success: 0x91ad98, Warning: 0xd0a562,
}

// The drawing code reads these names directly. usePalette swaps them on the
// UI thread; package initialization starts with the light set so derived
// values such as the native COLORREFs are never zero.
var (
	panelPaper         = lightPalette.Paper
	panelRail          = lightPalette.Rail
	panelInk           = lightPalette.Ink
	panelMuted         = lightPalette.Muted
	panelAccent        = lightPalette.Accent
	panelEdge          = lightPalette.Edge
	panelChip          = lightPalette.Chip
	panelSwitchOff     = lightPalette.SwitchOff
	panelHeaderStart   = lightPalette.HeaderStart
	panelHeaderEnd     = lightPalette.HeaderEnd
	panelSelection     = lightPalette.Selection
	panelSelectionEdge = lightPalette.SelectionEdge
	panelRailSelection = lightPalette.RailSelection
	panelDanger        = lightPalette.Danger
	panelCard          = lightPalette.Card
	panelCardShade     = lightPalette.CardShade
	panelHover         = lightPalette.Hover
	panelHoverEdge     = lightPalette.HoverEdge
	panelDisabled      = lightPalette.Disabled
	panelCue           = lightPalette.Cue
	panelFrame         = lightPalette.Frame
	panelSeparator     = lightPalette.Separator
	panelDivider       = lightPalette.Divider
	panelToolRing      = lightPalette.ToolRing
	panelToolInk       = lightPalette.ToolInk
	panelBadge         = lightPalette.Badge
	panelBadgeInk      = lightPalette.BadgeInk
	panelKnob          = lightPalette.Knob
	panelOnAccent      = lightPalette.OnAccent
	panelAccentShade   = lightPalette.AccentShade
	panelAccentFocus   = lightPalette.AccentFocus
	panelSuccess       = lightPalette.Success
	panelWarning       = lightPalette.Warning
	panelDark          bool
)

func usePalette(p uiPalette) {
	panelPaper, panelRail, panelInk, panelMuted = p.Paper, p.Rail, p.Ink, p.Muted
	panelAccent, panelEdge, panelChip, panelSwitchOff = p.Accent, p.Edge, p.Chip, p.SwitchOff
	panelHeaderStart, panelHeaderEnd = p.HeaderStart, p.HeaderEnd
	panelSelection, panelSelectionEdge, panelRailSelection, panelDanger = p.Selection, p.SelectionEdge, p.RailSelection, p.Danger
	panelCard, panelCardShade, panelHover, panelHoverEdge = p.Card, p.CardShade, p.Hover, p.HoverEdge
	panelDisabled, panelCue = p.Disabled, p.Cue
	panelFrame, panelSeparator, panelDivider, panelToolRing, panelToolInk = p.Frame, p.Separator, p.Divider, p.ToolRing, p.ToolInk
	panelBadge, panelBadgeInk, panelKnob, panelOnAccent = p.Badge, p.BadgeInk, p.Knob, p.OnAccent
	panelAccentShade, panelAccentFocus = p.AccentShade, p.AccentFocus
	panelSuccess, panelWarning = p.Success, p.Warning
	panelDark = p == darkPalette
}

func paletteFor(dark bool) uiPalette {
	if dark {
		return darkPalette
	}
	return lightPalette
}

// knobColor is the switch knob. White reads on the light slate accent; the
// pale dark-mode accent needs a dark knob instead.
func knobColor(on bool) uint32 {
	if on {
		return panelOnAccent
	}
	return panelKnob
}

func cardSurface(t float64) uint32   { return blend(panelCard, panelCardShade, t) }
func headerSurface(t float64) uint32 { return blend(panelHeaderStart, panelHeaderEnd, t) }
