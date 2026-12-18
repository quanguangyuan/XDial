package libbox

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

// AndroidRuleAssets reads one bounded file from the APK's PrivateConfig/RuleSets.
type AndroidRuleAssets interface {
	ReadRuleAsset(name string, limit int64) []byte
}

func emptyRuleCache(path string) bool {
	info, err := os.Lstat(path)
	return os.IsNotExist(err) || (err == nil && info.Mode().IsRegular() && info.Size() == 0)
}

// SeedAndroidRuleSets mirrors Apple's BundledRuleSets. Only fill missing
// binary copies. The normal preparation path still decides which rules apply.
func SeedAndroidRuleSets(profileJSON, basePath string, assets AndroidRuleAssets) {
	if assets == nil {
		return
	}
	var manifest map[string]string
	if json.Unmarshal(assets.ReadRuleAsset("manifest.json", maxNERuleSetBytes), &manifest) != nil || len(manifest) == 0 {
		return
	}
	profile, err := config.ParseRuntimeProfile([]byte(profileJSON))
	if err != nil {
		return
	}
	for i := range profile.RuleSets {
		rule := &profile.RuleSets[i]
		if !rule.Enabled || rule.Type != config.RuleSetTypeURL {
			continue
		}
		name := manifest[rule.URL]
		if !strings.HasSuffix(name, ".srs") || strings.ContainsAny(name, "/\\\x00") {
			continue
		}
		switch strings.ToLower(rule.Format) {
		case "srs", "binary", "auto", "":
		default:
			continue
		}
		path, format, err := offlineRuleLocation(rule, basePath)
		if err != nil || format != "binary" || !emptyRuleCache(path) {
			continue
		}
		content := assets.ReadRuleAsset(name, maxNERuleSetBytes)
		if _, err := validateNERuleSet(content, format, maxNERuleSetBytes); err != nil {
			continue
		}
		// Optional fallback. A failure must not prevent a normal online download.
		_ = storeNERuleSetCache(path, content, true)
	}
}
