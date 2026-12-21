package main

import (
	"strings"
	"unicode"
)

// sceneIcon mirrors one entry of the Mac ScenarioIconCatalog. The library
// stores only id, in the scenario's "icon" field, exactly as the Mac does.
// symbol is the Mac SF Symbol name and is kept for reference. Windows draws
// glyph from Segoe MDL2 Assets (present on Windows 10 and 11) where it owns
// the painting, and uses emoji in plain text such as combo boxes.
type sceneIcon struct {
	id, symbol, name, emoji string
	glyph                   rune
	names, ssids            []string
}

const sceneIconFont = "Segoe MDL2 Assets"

// Same order, ids, Chinese names and keywords as the Mac catalog.
var sceneIcons = []sceneIcon{
	{"home", "house", "家庭", "🏠", 0xE80F, []string{"家庭", "家里", "家用", "住宅", "home", "house", "residential"}, []string{"home", "house", "family"}},
	{"family", "person.2", "家人", "👪", 0xEBDA, []string{"家人", "亲子", "儿童", "family", "kids", "child", "parents"}, nil},
	{"office", "building.2", "公司", "🏢", 0xEC06, []string{"公司", "办公", "企业", "office", "corp", "company", "enterprise"}, []string{"office", "corp", "company", "enterprise"}},
	{"work", "briefcase", "工作", "💼", 0xE821, []string{"工作", "商务", "远程办公", "work", "business", "remote work"}, nil},
	{"hotel", "bed.double", "酒店", "🏨", 0xE8D7, []string{"酒店", "旅馆", "住宿", "宾馆", "全季", "华住", "hotel", "motel", "inn", "lodge"}, []string{"hotel", "motel", "inn", "lodge", "全季", "华住", "汉庭", "亚朵", "hilton", "marriott", "hyatt", "airbnb"}},
	{"travel", "airplane", "旅行", "✈", 0xE709, []string{"旅行", "出差", "机场", "飞行", "travel", "trip", "airport", "flight"}, []string{"airport", "airline", "flight"}},
	{"commute", "car", "通勤", "🚗", 0xE804, []string{"通勤", "车载", "汽车", "commute", "car", "drive"}, []string{"car", "auto"}},
	{"cafe", "cup.and.saucer", "咖啡馆", "☕", 0xEC32, []string{"咖啡", "咖啡馆", "coffee", "cafe", "café"}, []string{"coffee", "cafe", "café", "starbucks"}},
	{"public_wifi", "wifi", "公共 Wi-Fi", "📶", 0xE701, []string{"公共", "免费", "访客", "public", "free", "guest", "wifi"}, []string{"public", "free", "guest", "wifi"}},
	{"hotspot", "personalhotspot", "热点", "📱", 0xE88A, []string{"热点", "随身", "共享", "hotspot", "tether", "mobile"}, []string{"hotspot", "iphone", "android", "mobile"}},
	{"campus", "graduationcap", "校园", "🎓", 0xE7BE, []string{"学校", "校园", "大学", "school", "campus", "university", "college"}, []string{"campus", "university", "college", "eduroam"}},
	{"gaming", "gamecontroller", "游戏", "🎮", 0xE7FC, []string{"游戏", "电竞", "game", "gaming", "steam", "console"}, nil},
	{"video", "play.rectangle", "影音", "🎬", 0xE714, []string{"影音", "视频", "电视", "电影", "media", "video", "tv", "movie", "streaming"}, nil},
	{"music", "music.note", "音乐", "🎵", 0xEC4F, []string{"音乐", "音频", "music", "audio", "radio"}, nil},
	{"development", "terminal", "开发", "💻", 0xE756, []string{"开发", "编程", "测试", "dev", "development", "code", "coding", "test"}, nil},
	{"server", "externaldrive", "服务器", "🗄", 0xEDA2, []string{"服务器", "机房", "实验室", "server", "homelab", "nas", "lab"}, nil},
	{"cloud", "cloud", "云端", "☁", 0xE753, []string{"云端", "cloud", "aws", "gcp", "azure"}, nil},
	{"privacy", "hand.raised", "隐私", "✋", 0xE727, []string{"隐私", "匿名", "privacy", "private", "anonymous"}, nil},
	{"regional", "globe.asia.australia", "国内区域", "🌏", 0xE909, []string{"国内", "本地", "中国", "local", "region", "china", "cn", "domestic"}, nil},
	{"global", "globe", "全局", "🌐", 0xE774, []string{"全局", "全代理", "海外", "国际", "global", "worldwide", "overseas", "international"}, nil},
	{"direct", "arrow.left.arrow.right", "直连", "↔", 0xE8AB, []string{"直连", "不代理", "direct", "bypass", "no proxy"}, nil},
	{"secure", "lock.shield", "安全 VPN", "🛡", 0xEA18, []string{"安全", "代理", "secure", "vpn", "proxy", "tunnel"}, nil},
	{"general", "square.grid.2x2", "通用", "▦", 0xECA5, nil, nil},
}

// The last entry, like the Mac fallback.
func fallbackSceneIcon() sceneIcon { return sceneIcons[len(sceneIcons)-1] }

func sceneIconByID(id string) (sceneIcon, bool) {
	for _, v := range sceneIcons {
		if id != "" && v.id == id {
			return v, true
		}
	}
	return sceneIcon{}, false
}

// resolvedSceneIcon follows the Mac rule: a saved key always wins, and an
// unknown saved key (from a newer client) is a stable fallback instead of
// silently returning to automatic matching.
func resolvedSceneIcon(saved, name string, ssids []string) sceneIcon {
	if saved != "" {
		if v, ok := sceneIconByID(saved); ok {
			return v
		}
		return fallbackSceneIcon()
	}
	return automaticSceneIcon(name, ssids)
}

// automaticSceneIcon matches the scene name first, then saved Wi-Fi names.
func automaticSceneIcon(name string, ssids []string) sceneIcon {
	if v, ok := bestSceneIcon([]string{name}, false); ok {
		return v
	}
	if v, ok := bestSceneIcon(ssids, true); ok {
		return v
	}
	return fallbackSceneIcon()
}

func bestSceneIcon(values []string, ssid bool) (sceneIcon, bool) {
	var best sceneIcon
	bestScore, found := 0, false
	for index, value := range values {
		v := iconNormalize(value)
		if v == "" {
			continue
		}
		for _, p := range sceneIcons {
			keywords := p.names
			if ssid {
				keywords = p.ssids
			}
			for _, k := range keywords {
				score, ok := iconMatchScore(k, v)
				if !ok {
					continue
				}
				// Longer, exact keywords win; equal scores keep saved order.
				score += iconPriority(p.id) - index
				if !found || score > bestScore {
					best, bestScore, found = p, score, true
				}
			}
		}
	}
	return best, found
}

// Place and purpose words outrank generic words such as Guest, Wi-Fi or VPN.
func iconPriority(id string) int {
	switch id {
	case "public_wifi":
		return 0
	case "secure":
		return 100
	case "general":
		return -1000
	}
	return 300
}

func iconMatchScore(keyword, value string) (int, bool) {
	k := iconNormalize(keyword)
	if k == "" {
		return 0, false
	}
	n := len([]rune(k))
	if value == k {
		return 5000 + n, true
	}
	for _, w := range strings.Split(value, " ") {
		if w == k {
			return 4000 + n, true
		}
	}
	ascii := true
	for _, r := range k {
		if r > unicode.MaxASCII {
			ascii = false
			break
		}
	}
	if (!ascii || n >= 5 || k == "vpn") && strings.Contains(value, k) {
		return 2000 + n, true
	}
	return 0, false
}

// iconNormalize folds case, full-width forms and common Latin accents, then
// joins letter and digit runs with single spaces, like the Mac catalog.
func iconNormalize(s string) string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, string(cur))
			cur = cur[:0]
		}
	}
	for _, r := range s {
		if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFEE0
		}
		r = unicode.ToLower(r)
		if f, ok := iconAccents[r]; ok {
			r = f
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			cur = append(cur, r)
		} else {
			flush()
		}
	}
	flush()
	return strings.Join(words, " ")
}

var iconAccents = func() map[rune]rune {
	m := map[rune]rune{}
	for base, all := range map[rune]string{'a': "àáâãäåā", 'c': "çć", 'e': "èéêëē", 'i': "ìíîïī", 'n': "ñń", 'o': "òóôõöøō", 'u': "ùúûüū", 'y': "ýÿ"} {
		for _, r := range all {
			m[r] = base
		}
	}
	return m
}()

// sceneIconChoices lists 自动匹配 first, then every preset, for the scene
// editor. selected is the index of the saved key; an unknown saved key keeps
// its own entry so saving without a change never rewrites it.
func sceneIconChoices(sc sceneRow) (choices, keys []string, selected int) {
	auto, ok := sceneIconByID(sc.autoIcon)
	if !ok {
		auto = automaticSceneIcon(sc.name, nil)
	}
	choices = []string{auto.emoji + " 自动匹配 · " + auto.name}
	keys = []string{""}
	for _, p := range sceneIcons {
		choices = append(choices, p.emoji+" "+p.name)
		keys = append(keys, p.id)
		if sc.icon == p.id {
			selected = len(keys) - 1
		}
	}
	if sc.icon != "" && selected == 0 {
		f := fallbackSceneIcon()
		choices = append(choices, f.emoji+" 保留当前图标（此版本无法显示）")
		keys = append(keys, sc.icon)
		selected = len(keys) - 1
	}
	return choices, keys, selected
}

// sceneIconEdit returns the key to save, or false when the choice is the
// saved one and the field must stay untouched.
func sceneIconEdit(sc sceneRow, keys []string, selected int) (string, bool) {
	if selected < 0 || selected >= len(keys) || keys[selected] == sc.icon {
		return "", false
	}
	return keys[selected], true
}

// validSceneIconKey accepts automatic (empty) and the catalog keys. The
// editor only ever passes an unknown key back unchanged.
func validSceneIconKey(key string) bool {
	if key == "" {
		return true
	}
	_, ok := sceneIconByID(key)
	return ok
}

// sceneIcon resolves the row's icon without re-reading the library.
func (s sceneRow) sceneIcon() sceneIcon {
	if s.icon != "" {
		return resolvedSceneIcon(s.icon, "", nil)
	}
	if v, ok := sceneIconByID(s.autoIcon); ok {
		return v
	}
	return fallbackSceneIcon()
}

// iconGlyph reports a label that is exactly one Private Use Area glyph, which
// only the icon font can draw.
func iconGlyph(label string) bool {
	r := []rune(label)
	return len(r) == 1 && r[0] >= 0xE000 && r[0] <= 0xF8FF
}
