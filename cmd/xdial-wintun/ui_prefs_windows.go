package main

// The 外观 and 语言 rows open a short menu, like the Mac pickers. A choice
// is saved with the other general preferences and applies at once.

func chooseAppearance() {
	prefs := loadStartup()
	current := normalAppearance(prefs.Appearance)
	options := []string{appearanceSystem, appearanceLight, appearanceDark}
	items := make([]menuItem, len(options))
	for i, o := range options {
		items[i] = menuItem{title: appearanceLabel(o), checked: o == current}
	}
	i := pickForWindow(dialogOwner(), items)
	if i < 0 || i >= len(options) || options[i] == current {
		return
	}
	prefs.Appearance = options[i]
	if saveStartup(prefs) != nil {
		showError(errChanged)
		return
	}
	uiPreferencesChanged()
}

func chooseLanguage() {
	prefs := loadStartup()
	current := currentUILanguage()
	options := []uiLang{langChinese, langEnglish}
	items := make([]menuItem, len(options))
	for i, o := range options {
		items[i] = menuItem{title: o.displayName(), checked: o == current}
	}
	i := pickForWindow(dialogOwner(), items)
	if i < 0 || i >= len(options) || options[i] == current {
		return
	}
	prefs.Language = options[i].code()
	if saveStartup(prefs) != nil {
		showError(errChanged)
		return
	}
	uiPreferencesChanged()
}
