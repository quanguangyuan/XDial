package main

import "strings"

// selectionReason is the Mac ScenarioSelectionReason text on the scene card
// in automatic mode: the matched Wi-Fi, or the direct exit region. matched
// is false when no scene matched and the selection stays.
func selectionReason(ssid, country string, matched bool) string {
	switch {
	case ssid != "" && matched:
		return tr("已连上 Wi-Fi「"+ssid+"」", "Connected to Wi-Fi “"+ssid+"”")
	case country != "" && matched:
		zh, en := regionLabel(country)
		return tr("网络出口在"+zh, "Network exits in "+en)
	case country != "":
		zh, en := regionLabel(country)
		return tr("网络出口在"+zh+"，保持当前选择", "Network exits in "+en+". Keeping current selection.")
	}
	return "当前网络没有对应场景，保持当前选择"
}

// regionLabel names a region code the way macOS Locale does for the regions
// the scenes usually target. Other codes stay as the code.
func regionLabel(code string) (string, string) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if n, ok := regionNames[code]; ok {
		return n[0], n[1]
	}
	return code, code
}

var regionNames = map[string][2]string{
	"CN": {"中国大陆", "Chinese mainland"},
	"HK": {"中国香港", "Hong Kong"},
	"MO": {"中国澳门", "Macao"},
	"TW": {"中国台湾", "Taiwan"},
	"JP": {"日本", "Japan"},
	"KR": {"韩国", "South Korea"},
	"SG": {"新加坡", "Singapore"},
	"US": {"美国", "United States"},
	"GB": {"英国", "United Kingdom"},
	"DE": {"德国", "Germany"},
	"FR": {"法国", "France"},
	"CA": {"加拿大", "Canada"},
	"AU": {"澳大利亚", "Australia"},
	"MY": {"马来西亚", "Malaysia"},
	"TH": {"泰国", "Thailand"},
	"VN": {"越南", "Vietnam"},
	"ID": {"印度尼西亚", "Indonesia"},
	"PH": {"菲律宾", "Philippines"},
	"IN": {"印度", "India"},
	"NL": {"荷兰", "Netherlands"},
}
