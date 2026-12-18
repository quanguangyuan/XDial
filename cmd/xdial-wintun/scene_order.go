package main

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

// Validate both endpoints against the saved array. Swap complete records so
// future fields, nested rules and source ownership survive unchanged.
func moveScene(root editObject, p *config.Profile, src editSources, e catalogEdit) (string, error) {
	i, j := e.index, e.index+1
	if e.op == "sceneUp" {
		j = i - 1
	}
	var rows []json.RawMessage
	if json.Unmarshal(root["scenarios"], &rows) != nil || len(rows) != len(p.Scenarios) || i < 0 || j < 0 || i >= len(rows) || j >= len(rows) {
		return "", editInvalid
	}
	for _, k := range []int{i, j} {
		var raw struct{ ID string }
		if json.Unmarshal(rows[k], &raw) != nil || raw.ID == "" || raw.ID != p.Scenarios[k].ID || k == i && raw.ID != e.id {
			return "", errChanged
		}
		if src.remote(src.ScenarioSources[raw.ID]) {
			return "", errors.New("不能移动订阅场景或跨越订阅场景")
		}
	}
	// PickScenario uses the first matching trimmed SSID. Imported lists may
	// contain overlaps that the local activation editor would never create.
	names := map[string]bool{}
	for _, name := range p.Scenarios[i].MatchSSIDs {
		names[strings.TrimSpace(name)] = true
	}
	for _, name := range p.Scenarios[j].MatchSSIDs {
		if key := strings.TrimSpace(name); key != "" && names[key] {
			return "", errors.New("两个场景的 Wi-Fi 条件重复，请先在 F9 调整")
		}
	}
	rows[i], rows[j] = rows[j], rows[i]
	root["scenarios"] = editJSON(rows)
	return checkedResources(root)
}
