package main

import (
	"encoding/json"
	"errors"
	"fmt"
)

var errUpdate = errors.New("无法安全更新此来源。请选择有导入记录的本地来源，并检查本地修改和引用。")

// Only accept the core's line and rule changes for the selected file source.
// Preserve unrelated records and opaque fields, including global templates.
func mergeSourceUpdate(lib, candidate, id string) (string, string, error) {
	var root editObject
	var records []editObject
	var next struct{ Profiles []editObject }
	if json.Unmarshal([]byte(lib), &root) != nil || json.Unmarshal(root["profiles"], &records) != nil || json.Unmarshal([]byte(candidate), &next) != nil || len(records) != len(next.Profiles) {
		return "", "", errUpdate
	}
	for i, r := range records {
		var key string
		if json.Unmarshal(r["id"], &key) != nil || key != id {
			continue
		}
		n := next.Profiles[i]
		var old, base, updated editObject
		if json.Unmarshal(n["id"], &key) != nil || key != id || (len(r["source"]) > 0 && string(r["source"]) != "null") || json.Unmarshal(r["baseline"], &base) != nil || base == nil || json.Unmarshal(r["profile"], &old) != nil || json.Unmarshal(n["profile"], &updated) != nil {
			return "", "", errUpdate
		}
		summary := ""
		for _, field := range []string{"lines", "rule_sets"} {
			index := func(obj editObject) map[string]string {
				var rows []editObject
				if len(obj[field]) > 0 && json.Unmarshal(obj[field], &rows) != nil {
					return nil
				}
				m := map[string]string{}
				for _, row := range rows {
					var k string
					if json.Unmarshal(row["id"], &k) != nil || k == "" || m[k] != "" {
						return nil
					}
					m[k] = string(editJSON(row))
				}
				return m
			}
			b, o, u := index(base), index(old), index(updated)
			if b == nil || o == nil || u == nil {
				return "", "", errUpdate
			}
			added, changed, removed := 0, 0, 0
			for k, v := range o {
				if u[k] == v {
					continue
				}
				if b[k] != v {
					return "", "", errUpdate
				}
				if u[k] == "" {
					removed++
				} else {
					changed++
				}
			}
			for k := range u {
				if o[k] == "" {
					if b[k] != "" {
						return "", "", errUpdate
					}
					added++
				}
			}
			label := "线路"
			if field == "rule_sets" {
				label = "规则集"
				summary += "\n"
			}
			summary += fmt.Sprintf("%s　新增 %d　修改 %d　移除 %d", label, added, changed, removed)
			old[field] = updated[field]
		}
		r["profile"], r["baseline"] = editJSON(old), n["baseline"]
		root["profiles"] = editJSON(records)
		out, err := checkedResources(root)
		return out, summary, err
	}
	return "", "", errUpdate
}
