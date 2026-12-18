package config

import (
	"encoding/json"
	"fmt"
	"strings"
)

// MigrateProfileLibraryFetchLines upgrades only the original local record.
// Imported sources own their baselines. Never recreate removed rules or lines.
func MigrateProfileLibraryFetchLines(raw, seedJSON string) (string, error) {
	var seed struct {
		Format   string              `json:"format"`
		Schema   int                 `json:"schema_version"`
		Revision int                 `json:"revision"`
		Profile  *Profile            `json:"profile"`
		History  map[string][]string `json:"rule_set_fetch_line_history"`
	}
	if json.Unmarshal([]byte(seedJSON), &seed) != nil || seed.Format != "xdial-mobile-seed" || seed.Schema != 1 || seed.Revision < 1 || seed.Profile == nil {
		return "", fmt.Errorf("invalid mobile seed")
	}
	if len(seed.History) == 0 {
		return raw, nil
	}
	l, err := decodeLibrary(raw)
	if err != nil {
		return "", err
	}
	if l.SeedFetchRevision >= seed.Revision {
		return raw, nil
	}
	p := seed.Profile
	localID := p.ID
	if localID == "" || localID == libraryConfigurationID {
		localID = "default"
	}
	for id, history := range seed.History {
		rule := p.FindRuleSet(id)
		if rule == nil || rule.Type != RuleSetTypeURL || history == nil {
			return "", fmt.Errorf("invalid seed rule history")
		}
		for _, key := range append(history, rule.EffectiveFetchLineID()) {
			if key == "" || (key != builtinDirectLineID && p.FindLine(key) == nil) {
				return "", fmt.Errorf("unknown seed fetch line")
			}
		}
	}
	for _, record := range l.Profiles {
		if record.ID != localID || record.Baseline != nil || len(record.Source) > 0 {
			continue
		}
		var local Profile
		if err := json.Unmarshal(libraryJSON(record.Profile), &local); err != nil {
			return "", err
		}
		// Groups are global and can refer to members from multiple records.
		// Keep ordinary lines and VPN gateway matching scoped to the local record.
		var catalog Profile
		if len(l.Groups) != 0 {
			if err := json.Unmarshal(l.runtime()["lines"], &catalog.Lines); err != nil {
				return "", err
			}
		}
		resolve := func(id string) string {
			if source := p.FindLine(id); source != nil && source.IsGroup() {
				group := catalog.FindLine(id)
				if !source.Enabled || group == nil || group.Type != source.Type || validateGroupReferences(&catalog, group, true) != nil {
					return ""
				}
				return id
			}
			return seedFetchLine(p, &local, id)
		}
		rules := libraryObjects(record.Profile, "rule_sets")
		changed := false
		for _, rule := range rules {
			id := libraryString(rule, "id")
			history := seed.History[id]
			if len(history) == 0 || libraryString(rule, "type") != string(RuleSetTypeURL) {
				continue
			}
			shipped := p.FindRuleSet(id)
			if shipped.URL == "" || libraryString(rule, "url") != shipped.URL {
				continue
			}
			target := resolve(shipped.EffectiveFetchLineID())
			current := strings.TrimSpace(libraryString(rule, "fetch_line_id"))
			if current == "" {
				current = builtinDirectLineID
			}
			if target == "" || current == target {
				continue
			}
			for _, old := range history {
				if current == old || current == resolve(old) {
					rule["fetch_line_id"] = libraryJSON(target)
					changed = true
					break
				}
			}
		}
		if changed {
			record.Profile["rule_sets"] = libraryJSON(rules)
		}
	}
	// Commit the revision and edits together. A later manual change to an old
	// value must survive reopening the same build.
	l.SeedFetchRevision = seed.Revision
	return encodeLibrary(l)
}

// An existing VPN may have been assigned a different local ID. Never guess
// between multiple accounts or reuse an ID pointing to a different gateway.
func seedFetchLine(seed, local *Profile, id string) string {
	if id == builtinDirectLineID {
		return id
	}
	source := seed.FindLine(id)
	if source == nil || !source.Enabled {
		return ""
	}
	if line := local.FindLine(id); line != nil {
		if !line.Enabled || line.Type != source.Type || (line.Type == LineTypeVPN && !strings.EqualFold(line.VPNServer, source.VPNServer)) {
			return ""
		}
		return id
	}
	if source.Type != LineTypeVPN || source.VPNServer == "" {
		return ""
	}
	mapped := ""
	for _, line := range local.Lines {
		if line.Type == LineTypeVPN && line.Enabled && strings.EqualFold(source.VPNServer, line.VPNServer) {
			if mapped != "" {
				return ""
			}
			mapped = line.ID
		}
	}
	return mapped
}
