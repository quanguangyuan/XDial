package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

// Retain counts only. SSIDs and region codes never become tray labels.
type activationSummary struct {
	wifi, regions, conflicts       int
	invalidRegions, regionFallback bool
}

func activationSummaries(scenes []config.Scenario, raw json.RawMessage) map[string]activationSummary {
	regions, err := regionTable(editObject{regionKey: raw})
	counts := map[string]int{}
	for _, owner := range regions {
		counts[owner]++
	}
	// Match mobile.PickScenario: ignore blanks, trim and compare case-sensitively.
	frequency := map[string]int{}
	for _, s := range scenes {
		for _, name := range s.MatchSSIDs {
			if key := strings.TrimSpace(name); key != "" {
				frequency[key]++
			}
		}
	}
	out := make(map[string]activationSummary, len(scenes))
	for _, s := range scenes {
		summary := activationSummary{regions: counts[s.ID], invalidRegions: err != nil, regionFallback: regions["*"] == s.ID && s.ID != ""}
		seen := map[string]bool{}
		for _, name := range s.MatchSSIDs {
			key := strings.TrimSpace(name)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			summary.wifi++
			if frequency[key] > 1 {
				summary.conflicts++
			}
		}
		out[s.ID] = summary
	}
	return out
}

func (s activationSummary) label() string {
	regions := fmt.Sprintf("地区 %d", s.regions)
	if s.invalidRegions {
		regions = "地区表无效"
	}
	label := fmt.Sprintf("Wi-Fi %d · %s", s.wifi, regions)
	if s.conflicts > 0 {
		label += fmt.Sprintf(" · Wi-Fi 重复 %d 项", s.conflicts)
	}
	return label
}
