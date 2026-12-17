package libbox

import (
	"encoding/json"
	"errors"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// Only decode fields needed for region selection. Neither city nor the
// reported public IP belongs in the observation or its diagnostics.
func parseAndroidTencentCountry(body []byte) (string, error) {
	var reply struct {
		Ret      *int   `json:"ret"`
		Country  string `json:"country"`
		Province string `json:"province"`
	}
	invalid := errors.New("unrecognized Tencent region")
	if json.Unmarshal(body, &reply) != nil || reply.Ret == nil || *reply.Ret != 0 {
		return "", invalid
	}
	name := strings.TrimSpace(reply.Country)
	switch name {
	case "中国", "中华人民共和国", "CN":
		// A bare country name cannot distinguish the configured CN/HK/MO/TW choices.
		name = strings.TrimSpace(reply.Province)
		switch strings.TrimSuffix(strings.TrimSuffix(name, "省"), "市") {
		case "北京", "天津", "上海", "重庆", "河北", "山西", "辽宁", "吉林", "黑龙江", "江苏", "浙江", "安徽", "福建", "江西", "山东", "河南", "湖北", "湖南", "广东", "海南", "四川", "贵州", "云南", "陕西", "甘肃", "青海", "内蒙古", "内蒙古自治区", "广西", "广西壮族自治区", "西藏", "西藏自治区", "宁夏", "宁夏回族自治区", "新疆", "新疆维吾尔自治区":
			return "CN", nil
		}
		return androidSpecialRegion(name)
	}
	if code, err := androidSpecialRegion(name); err == nil {
		return code, nil
	}
	if name != "" {
		names := display.Regions(language.SimplifiedChinese)
		for _, r := range language.Supported.Regions() {
			if r.IsCountry() && !r.IsPrivateUse() && r.String() != "CN" && (name == r.String() || name == names.Name(r)) {
				return validateCountryCode(r.String())
			}
		}
	}
	return "", invalid
}

func androidSpecialRegion(name string) (string, error) {
	switch name {
	case "中国香港", "香港", "香港特别行政区", "中国香港特别行政区", "HK":
		return "HK", nil
	case "中国澳门", "澳门", "澳门特别行政区", "中国澳门特别行政区", "MO":
		return "MO", nil
	case "中国台湾", "台湾", "台湾省", "中国台湾省", "TW":
		return "TW", nil
	}
	return "", errors.New("unknown region")
}
