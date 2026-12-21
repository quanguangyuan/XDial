package main

import (
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
)

// The Windows client is written in Chinese, like the Mac source. English is
// produced in two ways:
//
//   - tr(zh, en) at the few places that build a sentence from numbers or
//     other values, mirroring state.tr on the Mac;
//   - uiText at the display boundary (panel text, owner-drawn labels, menus,
//     message boxes, static controls) for fixed strings in enText.
//
// uiText never runs on edit controls or saved data, so translation cannot
// write English into the library. Configuration names and other user text
// stay unchanged, as on the Mac, unless one is literally a table entry.
var uiLanguage atomic.Int32

func setUILanguage(l uiLang) { uiLanguage.Store(int32(l)) }
func currentUILanguage() uiLang {
	return uiLang(uiLanguage.Load())
}
func uiEnglish() bool { return currentUILanguage() == langEnglish }

func tr(zh, en string) string {
	if uiEnglish() {
		return en
	}
	return zh
}

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// Composite labels are joined with these separators. A label without an
// exact entry is translated part by part; parts without an entry (names,
// numbers, addresses) pass through. A label in which no part has an entry
// is returned unchanged.
var textSeparators = []struct{ zh, en string }{
	{"\n\n", "\n\n"}, {"\n", "\n"}, {"  ·  ", "  ·  "}, {" · ", " · "},
	{"　", "  "}, // full-width space before an F-key hint
	{"：", ": "}, {"。", ". "},
}

func uiText(s string) string {
	if !uiEnglish() || !hasHan(s) {
		return s
	}
	return translateText(s)
}

func translateText(s string) string {
	if en, ok := enText[s]; ok {
		return en
	}
	trimmed := strings.TrimSpace(s)
	if trimmed != s && trimmed != "" {
		lead := s[:strings.Index(s, trimmed)]
		return lead + translateText(trimmed) + s[len(lead)+len(trimmed):]
	}
	for _, sep := range textSeparators {
		if !strings.Contains(s, sep.zh) {
			continue
		}
		parts := strings.Split(s, sep.zh)
		changed := false
		for i, p := range parts {
			if hasHan(p) {
				if t := translateText(p); t != p {
					parts[i], changed = t, true
				}
			}
		}
		if !changed {
			return s
		}
		return strings.TrimRight(strings.Join(parts, sep.en), " ")
	}
	return s
}

var zhText = sync.OnceValue(func() map[string]string {
	m := make(map[string]string, len(enText))
	for zh, en := range enText {
		if old, ok := m[en]; !ok || zh < old {
			m[en] = zh
		}
	}
	return m
})

// chineseText maps a caption shown in English back to its Chinese source,
// so a window can be relabeled after a language change.
func chineseText(s string) string {
	if hasHan(s) {
		return s
	}
	if zh, ok := zhText()[s]; ok {
		return zh
	}
	return s
}
