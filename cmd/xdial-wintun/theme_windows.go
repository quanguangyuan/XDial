package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Appearance and language for the tray thread. Every window, the custom
// drawing and the native controls read the palette variables, so a change
// only needs a repaint. Titles of captioned windows, including message
// boxes, get the immersive dark title bar from a thread-local CBT hook
// before they are first activated.

var (
	dwmapi       = windows.NewLazySystemDLL("dwmapi.dll")
	uiKernel32   = windows.NewLazySystemDLL("kernel32.dll")
	settingsCard = colorRef(panelCard)
)

const personalizeKey = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`

// systemAppsLight reads the Windows app mode. A missing value means light.
func systemAppsLight() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, personalizeKey, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err != nil || v != 0
}

func windowsUILanguage() uint16 {
	r, _, _ := uiKernel32.NewProc("GetUserDefaultUILanguage").Call()
	return uint16(r)
}

// refreshNativeColors keeps the COLORREFs of native controls in step with
// the palette.
func refreshNativeColors() {
	settingsCanvas = colorRef(panelPaper)
	settingsRail = colorRef(panelRail)
	settingsInk = colorRef(panelInk)
	settingsMuted = colorRef(panelMuted)
	settingsAccent = colorRef(panelAccent)
	settingsEdge = colorRef(panelEdge)
	settingsCard = colorRef(panelCard)
}

// applyUIPreferences resolves the saved choices against Windows and reports
// what changed.
func applyUIPreferences() (theme, language bool) {
	prefs := loadStartup()
	if dark := useDark(prefs.Appearance, systemAppsLight()); dark != panelDark {
		usePalette(paletteFor(dark))
		refreshNativeColors()
		theme = true
	}
	if l := resolveLanguage(prefs.Language, windowsUILanguage()); l != currentUILanguage() {
		setUILanguage(l)
		language = true
	}
	return theme, language
}

// editColors prepares a native edit control on a card surface.
func editColors(dc uintptr, ink uintptr) uintptr {
	gdi.NewProc("SetTextColor").Call(dc, ink)
	gdi.NewProc("SetBkColor").Call(dc, settingsCard)
	return settingsBrush(dc, settingsCard)
}

// styleTitleBar asks DWM for a title bar matching the palette. Attribute 20
// is DWMWA_USE_IMMERSIVE_DARK_MODE; Windows 10 before 20H1 used 19.
func styleTitleBar(hwnd uintptr) {
	style, _, _ := user32.NewProc("GetWindowLongW").Call(hwnd, ^uintptr(15)) // GWL_STYLE
	if style&0x00c00000 != 0x00c00000 {                                      // WS_CAPTION
		return
	}
	on := int32(0)
	if panelDark {
		on = 1
	}
	set := dwmapi.NewProc("DwmSetWindowAttribute")
	if set.Find() != nil {
		return
	}
	if r, _, _ := set.Call(hwnd, 20, uintptr(unsafe.Pointer(&on)), 4); r != 0 {
		set.Call(hwnd, 19, uintptr(unsafe.Pointer(&on)), 4)
	}
}

var themeHook uintptr
var themeHookCallback = windows.NewCallback(func(code, w, l uintptr) uintptr {
	if int32(code) == 5 { // HCBT_ACTIVATE: the window exists and is about to show
		styleTitleBar(w)
		setAppIcon(w)
	}
	r, _, _ := user32.NewProc("CallNextHookEx").Call(themeHook, code, w, l)
	return r
})

// startUITheme applies the saved appearance and language and watches window
// activation on the calling thread. Call it on the locked UI thread before
// creating windows; the returned function removes the hook.
func startUITheme() func() {
	applyUIPreferences()
	thread := windows.GetCurrentThreadId()
	themeHook, _, _ = user32.NewProc("SetWindowsHookExW").Call(5, themeHookCallback, 0, uintptr(thread)) // WH_CBT
	return func() {
		if themeHook != 0 {
			user32.NewProc("UnhookWindowsHookEx").Call(themeHook)
			themeHook = 0
		}
	}
}

// themeSettingChanged handles WM_SETTINGCHANGE. Windows names the app mode
// change "ImmersiveColorSet". The name is compared in place, so the pointer
// in lParam is never converted.
func themeSettingChanged(l uintptr) {
	if l == 0 {
		return
	}
	if r, _, _ := uiKernel32.NewProc("lstrcmpiW").Call(l, uintptr(unsafe.Pointer(wide("ImmersiveColorSet")))); r != 0 {
		return
	}
	uiPreferencesChanged()
}

// uiPreferencesChanged repaints every window of the tray thread after the
// appearance or language changed.
func uiPreferencesChanged() {
	theme, language := applyUIPreferences()
	if !theme && !language {
		return
	}
	if language && settingsWindow != nil && settingsWindow.hwnd != 0 {
		relabelWindow(settingsWindow.hwnd)
	}
	user32.NewProc("EnumThreadWindows").Call(uintptr(windows.GetCurrentThreadId()), restyleCallback, 0)
	if s := settingsWindow; s != nil && s.hwnd != 0 && !s.busy {
		s.busy = true
		s.refresh()
		s.busy = false
	}
	refreshTray()
}

var restyleCallback = windows.NewCallback(func(hwnd, _ uintptr) uintptr {
	styleTitleBar(hwnd)
	// RDW_INVALIDATE | RDW_ERASE | RDW_FRAME | RDW_ALLCHILDREN
	user32.NewProc("RedrawWindow").Call(hwnd, 0, 0, 0x1|0x4|0x400|0x80)
	return 1
})

// fitFace returns the font for a single-line label. The layouts were sized
// for Chinese; an English label that would end in an ellipsis is set up to
// a fifth smaller first.
func fitFace(dc uintptr, key [3]int, family, label string, width int32) uintptr {
	face := cachedFace(key, family)
	if !uiEnglish() || width <= 0 || key[0] < 10 || label == "" {
		return face
	}
	text, err := windows.UTF16FromString(label)
	if err != nil {
		return face
	}
	var size struct{ cx, cy int32 }
	old, _, _ := gdi.NewProc("SelectObject").Call(dc, face)
	ok, _, _ := gdi.NewProc("GetTextExtentPoint32W").Call(dc, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), uintptr(unsafe.Pointer(&size)))
	gdi.NewProc("SelectObject").Call(dc, old)
	if ok == 0 || size.cx <= width {
		return face
	}
	key[0] = max(key[0]*4/5, key[0]*int(width)/int(size.cx))
	return cachedFace(key, family)
}

// relabelWindow switches the fixed captions of a dialog and its buttons and
// static texts to the current language. Edit controls, lists and combo boxes
// hold user data and are left alone.
func relabelWindow(hwnd uintptr) {
	relabel(hwnd)
	user32.NewProc("EnumChildWindows").Call(hwnd, relabelCallback, 0)
}

var relabelCallback = windows.NewCallback(func(hwnd, _ uintptr) uintptr {
	if fixedCaption(hwnd) {
		relabel(hwnd)
	}
	return 1
})

// fixedCaption reports whether a control shows a caption rather than data.
// Edit controls and combo boxes hold user input, account fields and
// queries, which must reach the library exactly as typed.
func fixedCaption(ctrl uintptr) bool {
	var class [16]uint16
	n, _, _ := user32.NewProc("GetClassNameW").Call(ctrl, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
	switch windows.UTF16ToString(class[:n]) {
	case "Button", "Static":
		return true
	}
	return false
}

// captionText translates text bound for a button or static control.
func captionText(ctrl uintptr, text string) string {
	if !uiEnglish() || !hasHan(text) || !fixedCaption(ctrl) {
		return text
	}
	return uiText(text)
}

func relabel(hwnd uintptr) {
	var buf [256]uint16
	n, _, _ := user32.NewProc("GetWindowTextW").Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || int(n) >= len(buf)-1 {
		return
	}
	text := windows.UTF16ToString(buf[:n])
	if next := uiText(chineseText(text)); next != text {
		user32.NewProc("SetWindowTextW").Call(hwnd, uintptr(unsafe.Pointer(wide(next))))
	}
}
