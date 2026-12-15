package main

import (
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"unicode"

	"github.com/kafeifei/xdial/core/config"
	"golang.org/x/net/idna"
)

func ruleReferences(p *config.Profile) map[string]int {
	refs := map[string]int{}
	for _, s := range p.Scenarios {
		for _, b := range s.Bindings {
			refs[b.RuleSetID]++
		}
	}
	return refs
}

// Only a nonempty list of canonical IPv4 networks can be inverted here.
// Imported domain, mixed and compound exclusions must remain read-only.
func canExclude(domains, blocks []string) bool {
	if len(domains) != 0 || len(blocks) == 0 {
		return false
	}
	for _, block := range blocks {
		p, err := netip.ParsePrefix(block)
		if err != nil || !p.Addr().Is4() || p != p.Masked() {
			return false
		}
	}
	return true
}

func simpleManual(r *config.RuleSet) bool {
	return r != nil && r.Type == config.RuleSetTypeManual && (!r.Invert || canExclude(r.Domains, r.CIDRs)) && !r.NoResolve && len(r.NativeRule) == 0 && len(r.Conditions) == 0 && len(r.Applications) == 0 && len(r.Processes) == 0 && r.URL == ""
}

func manualTokens(text string, network bool) ([]string, error) {
	var values []string
	seen := make(map[string]bool)
	for _, v := range strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || r == ',' || r == '，' }) {
		if network {
			if ip, err := netip.ParseAddr(v); err == nil && ip.Zone() == "" {
				v = netip.PrefixFrom(ip, ip.BitLen()).String()
			}
			prefix, err := netip.ParsePrefix(v)
			if err != nil || prefix != prefix.Masked() || prefix.Addr().Is4In6() {
				return nil, errors.New("请填写有效 IP 或网络前缀，网段需从网络地址开始")
			}
			v = prefix.String()
		} else {
			ascii, err := idna.Lookup.ToASCII(v)
			v = strings.TrimSuffix(ascii, ".")
			if err != nil || strings.ContainsAny(v, ":/") || !validVPNServer(v) {
				return nil, errors.New("请填写域名后缀，不含通配符、协议、路径或端口")
			}
			if _, err := netip.ParseAddr(v); err == nil {
				return nil, errors.New("请将 IP 地址填入网段栏")
			}
		}
		if !seen[v] {
			values = append(values, v)
			seen[v] = true
		}
	}
	return values, nil
}

var errRuleCopyName = errors.New("请为副本填写同一来源内未使用的规则名称")

func manualRuleRecord(raw json.RawMessage) (editObject, editObject, []editObject, error) {
	var record, profile editObject
	var rules []editObject
	if json.Unmarshal(raw, &record) != nil || json.Unmarshal(record["profile"], &profile) != nil || profile == nil {
		return nil, nil, nil, editInvalid
	}
	if data := profile["rule_sets"]; data != nil && json.Unmarshal(data, &rules) != nil {
		return nil, nil, nil, editInvalid
	}
	return record, profile, rules, nil
}

func editManualRule(root editObject, p *config.Profile, src editSources, e catalogEdit) (string, error) {
	id := e.id
	creating := id == ""
	owner := src.EditingProfileID
	if creating {
		if e.op != "manualRule" {
			return "", editInvalid
		}
		id = editNewID("rule-")
	} else {
		if !simpleManual(p.FindRuleSet(id)) {
			return "", errors.New("仅支持编辑本地普通手动规则")
		}
		owner = ""
		for _, rec := range src.Profiles {
			for _, r := range rec.Profile.Rules {
				if r.ID == id {
					owner = rec.ID
				}
			}
		}
		if owner == "" {
			return "", editInvalid
		}
		if e.op != "copyRule" && ruleReferences(p)[id] > 0 && (e.op == "removeRule" || !e.enabled && p.FindRuleSet(id).Enabled) {
			return "", errors.New("规则仍被引用，请先在所有场景移除映射")
		}
	}
	idx := slices.IndexFunc(src.Profiles, func(r editRecord) bool { return r.ID == owner })
	if idx < 0 || src.Profiles[idx].Source != nil {
		return "", errors.New("订阅来源不可修改")
	}
	var records []json.RawMessage
	if json.Unmarshal(root["profiles"], &records) != nil || len(records) != len(src.Profiles) {
		return "", editInvalid
	}
	record, profile, rules, err := manualRuleRecord(records[idx])
	if err != nil {
		return "", err
	}
	j := len(rules)
	if creating {
		rules = append(rules, editObject{"id": editJSON(id), "type": editJSON(config.RuleSetTypeManual)})
	} else {
		j = slices.IndexFunc(rules, func(row editObject) bool { var key string; return json.Unmarshal(row["id"], &key) == nil && key == id })
		if j < 0 {
			return "", editInvalid
		}
	}
	if e.op == "copyRule" {
		// Read from the owning profile, even when a different editor is selected.
		// Check names at the destination and never merge profile metadata.
		original := rules[j]
		if e.targetSourceID != "" && e.index != idx {
			idx = e.index
			record, profile, rules, err = manualRuleRecord(records[idx])
			if err != nil {
				return "", err
			}
		}
		for _, row := range rules {
			var name string
			if raw := row["name"]; raw != nil && json.Unmarshal(raw, &name) != nil {
				return "", editInvalid
			}
			if strings.EqualFold(safeLabel(name), safeLabel(e.name)) {
				return "", errRuleCopyName
			}
		}
		next := editObject{"id": editJSON(editNewID("rule-")), "name": editJSON(e.name), "type": editJSON(config.RuleSetTypeManual)}
		for _, key := range []string{"enabled", "domains", "cidrs", "invert"} {
			if raw := original[key]; raw != nil {
				next[key] = raw
			}
		}
		rules = append(rules, next)
	} else if e.op == "removeRule" {
		rules = slices.Delete(rules, j, j+1)
	} else {
		domains, err := manualTokens(e.domains, false)
		if err != nil {
			return "", err
		}
		blocks, err := manualTokens(e.networks, true)
		if err != nil {
			return "", err
		}
		if len(domains)+len(blocks) == 0 {
			return "", errors.New("请至少填写一个域名或网段")
		}
		r := rules[j]
		if e.invert {
			if !canExclude(domains, blocks) {
				return "", errors.New("排除模式仅支持 IPv4 地址或网段，请移除域名和 IPv6 条目。")
			}
			r["invert"] = editJSON(true)
		} else {
			delete(r, "invert")
		}
		r["name"] = editJSON(e.name)
		r["enabled"] = editJSON(e.enabled)
		for key, values := range map[string][]string{"domains": domains, "cidrs": blocks} {
			if len(values) == 0 {
				delete(r, key)
			} else {
				r[key] = editJSON(values)
			}
		}
	}
	profile["rule_sets"] = editJSON(rules)
	record["profile"] = editJSON(profile)
	records[idx] = editJSON(record)
	root["profiles"] = editJSON(records)
	return checkedResources(root)
}

// Only fetch the matching text for the lifetime of an explicit edit. It does
// not belong in the tray projection or in diagnostic messages.
func (c catalog) manualDraft(lib, id string) (catalogEdit, error) {
	if err := c.checkSnapshot(lib); err != nil {
		return catalogEdit{}, err
	}
	raw, err := config.ProfileLibraryRuntime(lib)
	if err != nil {
		return catalogEdit{}, errLibrary
	}
	p, err := config.ParseProfile([]byte(raw))
	if err != nil {
		return catalogEdit{}, errLibrary
	}
	r := p.FindRuleSet(id)
	if !simpleManual(r) || !slices.ContainsFunc(c.rules, func(row ruleRow) bool { return row.id == id && row.editable }) {
		return catalogEdit{}, editInvalid
	}
	return catalogEdit{op: "manualRule", id: id, name: r.Name, enabled: r.Enabled, invert: r.Invert, domains: strings.Join(r.Domains, "\r\n"), networks: strings.Join(r.CIDRs, "\r\n")}, nil
}
