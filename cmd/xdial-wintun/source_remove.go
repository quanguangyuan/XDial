package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/windowsdesktop"
	"slices"
)

var errSourceUsed = errors.New("来源仍有依赖，无法移除。请检查场景、线路组和下载引用。")

func (c catalog) sourceRemoval(lib string) (string, string, error) {
	if c.checkSnapshot(lib) != nil {
		return "", "", errChanged
	}
	if len(c.sources) < 2 {
		return "", "", errors.New("至少保留一个配置来源")
	}
	i := slices.IndexFunc(c.sources, func(s sourceRow) bool { return s.ID == c.editorID })
	if i < 0 || c.sources[i].Remote {
		return "", "", errors.New("仅可移除当前本地来源")
	}
	var src editSources
	var root editObject
	var records []json.RawMessage
	if json.Unmarshal([]byte(lib), &src) != nil || json.Unmarshal([]byte(lib), &root) != nil || json.Unmarshal(root["profiles"], &records) != nil || len(records) != len(c.sources) || src.EditingProfileID != c.editorID || src.Profiles[i].ID != c.editorID || src.Profiles[i].Source != nil {
		return "", "", errChanged
	}
	r := src.Profiles[i]
	// Exclude downloads owned by the departing source itself.
	raw, err := config.ProfileLibraryRuntime(lib)
	if err != nil {
		return "", "", errLibrary
	}
	p, err := config.ParseProfile([]byte(raw))
	if err != nil {
		return "", "", errLibrary
	}
	owned := map[string]bool{}
	refs := ruleReferences(p)
	rules, lines := 0, 0
	for _, v := range r.Profile.Rules {
		owned[v.ID] = true
		rules += refs[v.ID]
	}
	p.RuleSets = slices.DeleteFunc(p.RuleSets, func(v config.RuleSet) bool { return owned[v.ID] })
	uses := lineReferences(p, src.Profiles)
	for _, v := range r.Profile.Lines {
		if c.line(v.ID).protected {
			return "", "", errors.New("来源含受保护的 VPN 线路，无法移除")
		}
		lines += len(uses[v.ID])
	}
	if lines+rules > 0 {
		return "", "", fmt.Errorf("线路仍有 %d 处引用，规则集仍有 %d 处引用。请先检查 F3 和 F8 的引用详情。", lines, rules)
	}
	candidate, err := config.RemoveProfileLibrarySource(lib, r.ID)
	if err != nil {
		return "", "", errSourceUsed
	}
	// Keep opaque extensions in surviving records and at the library root.
	var result editObject
	if json.Unmarshal([]byte(candidate), &result) != nil {
		return "", "", errLibrary
	}
	root["profiles"] = editJSON(slices.Delete(records, i, i+1))
	for _, key := range []string{"editingProfileID", "legacyIdentitySourceID", "scenarioSources", "groupSources"} {
		if val, ok := result[key]; ok {
			root[key] = val
		} else {
			delete(root, key)
		}
	}
	next, err := checkedResources(root)
	if err != nil {
		return "", "", errSourceUsed
	}
	first := 0
	if i == 0 {
		first = 1
	}
	body := fmt.Sprintf("移除第 %d 项 · %s\n将删除 %d 条线路和 %d 个规则集。其他资源对它们的引用为 0。\n编辑来源将切换到 %s。\n\n保留场景、线路组和原文件。此操作无法撤销，确认移除？", i+1, c.editor, len(r.Profile.Lines), len(r.Profile.Rules), c.sources[first].Name)
	return next, body, nil
}

func (c catalog) reviewSourceRemoval(s *windowsdesktop.Store, current func() bool, confirm func(string) bool) (catalog, error) {
	if !current() {
		return c, errChanged
	}
	lib, err := s.Text()
	if err != nil {
		return c, errLibrary
	}
	next, body, err := c.sourceRemoval(lib)
	if err != nil {
		return c, err
	}
	after, err := projectLibrary(next)
	if err != nil || after.active != c.active || after.automatic != c.automatic || len(after.sources) != len(c.sources)-1 {
		return c, errSourceUsed
	}
	if !confirm(body) {
		return c, nil
	}
	if !current() {
		return c, errChanged
	}
	if err = s.Save(next); err != nil {
		if errors.Is(err, windowsdesktop.ErrConflict) {
			return c, errChanged
		}
		return c, errLibrary
	}
	return after, nil
}
