package main

import (
	"encoding/json"
	"errors"
	"strings"
)

var errCopyName = errors.New("请为副本填写不同的场景名称")

// Copy only routing fields from the schema-3 scene. Keep raw binding data
// intact, including condition subsets and interleaved match order. No source
// profile, activation trigger or runtime metadata is duplicated.
func copyScene(root editObject, src editSources, e catalogEdit) (string, error) {
	if e.id == "" || src.remote(src.ScenarioSources[e.id]) {
		return "", errors.New("只能复制本地场景")
	}
	var scenes []editObject
	if json.Unmarshal(root["scenarios"], &scenes) != nil {
		return "", editInvalid
	}
	var original editObject
	for _, s := range scenes {
		var id, name string
		if json.Unmarshal(s["id"], &id) != nil {
			return "", editInvalid
		}
		if raw := s["name"]; raw != nil && json.Unmarshal(raw, &name) != nil {
			return "", editInvalid
		}
		if strings.EqualFold(safeLabel(name), safeLabel(e.name)) {
			return "", errCopyName
		}
		if id == e.id {
			original = s
		}
	}
	if original == nil {
		return "", editInvalid
	}
	id := editNewID("scene-")
	next := editObject{"id": editJSON(id), "name": editJSON(e.name)}
	for _, key := range []string{"default_line_id", "default_subscription_id", "bindings", "match_order", "icon"} {
		if raw := original[key]; raw != nil {
			next[key] = raw
		}
	}
	root["scenarios"] = editJSON(append(scenes, next))
	if owner := src.ScenarioSources[e.id]; owner != "" {
		src.ScenarioSources[id] = owner
		root["scenarioSources"] = editJSON(src.ScenarioSources)
	}
	return checkedResources(root)
}
