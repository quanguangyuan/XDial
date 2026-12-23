package main

// Appearance and language follow the Mac 外观与语言 page. The stored values
// use the Mac raw values: appearance "system", "light" or "dark", language
// "zh-CN" or "en". An empty value follows Windows, like a Mac install that
// never saved a choice.
const (
	appearanceSystem = "system"
	appearanceLight  = "light"
	appearanceDark   = "dark"
	languageChinese  = "zh-CN"
	languageEnglish  = "en"
)

// normalAppearance maps an unknown or empty value to following the system.
func normalAppearance(v string) string {
	switch v {
	case appearanceLight, appearanceDark:
		return v
	}
	return appearanceSystem
}

// useDark resolves the appearance choice against the Windows app theme
// (AppsUseLightTheme). A missing registry value means light, as on Windows.
func useDark(choice string, systemLight bool) bool {
	switch normalAppearance(choice) {
	case appearanceLight:
		return false
	case appearanceDark:
		return true
	}
	return !systemLight
}

// appearanceLabel is the Chinese label of a stored choice; the display
// boundary translates it.
func appearanceLabel(v string) string {
	switch normalAppearance(v) {
	case appearanceLight:
		return "浅色"
	case appearanceDark:
		return "深色"
	}
	return "系统"
}

// uiPrefs is stored inline in startup.json as "appearance" and "language".
type uiPrefs struct {
	Appearance string `json:"appearance,omitempty"`
	Language   string `json:"language,omitempty"`
}

type uiLang int32

const (
	langChinese uiLang = iota
	langEnglish
)

// resolveLanguage mirrors Lang.system on the Mac: Chinese when the user's
// first language is any Chinese variant, otherwise English. Windows reports
// a LANGID whose low ten bits are the primary language (LANG_CHINESE 0x04).
func resolveLanguage(saved string, windowsUILanguage uint16) uiLang {
	switch saved {
	case languageChinese:
		return langChinese
	case languageEnglish:
		return langEnglish
	}
	if windowsUILanguage&0x3ff == 0x04 {
		return langChinese
	}
	return langEnglish
}

func (l uiLang) code() string {
	if l == langEnglish {
		return languageEnglish
	}
	return languageChinese
}

// displayName matches the Mac picker, which shows each language in itself.
func (l uiLang) displayName() string {
	if l == langEnglish {
		return "English"
	}
	return "简体中文"
}
