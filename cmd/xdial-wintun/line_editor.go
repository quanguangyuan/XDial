package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

var lineKinds = []config.LineType{config.LineTypeVPN, config.LineTypeTrojan, config.LineTypeShadowsocks, config.LineTypeVMess, config.LineTypeAnyTLS, config.LineTypeTailscale}
var lineTitles = []string{"AnyConnect", "Trojan", "Shadowsocks", "VMess", "AnyTLS", "Tailscale"}
var ssMethods = []string{"2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "aes-128-gcm", "aes-256-gcm", "chacha20-ietf-poly1305"}

func protocolTitle(k config.LineType) string {
	if i := slices.Index(lineKinds, k); i >= 0 {
		return lineTitles[i]
	}
	if k == config.LineTypeDirect {
		return "直连"
	}
	return string(k)
}
func editableEndpoint(k config.LineType) bool { return slices.Index(lineKinds, k) > 0 }
func endpointFields(k config.LineType, l config.Line) []formField {
	fields := []formField{{Label: "线路名称", Value: l.Name}}
	if k == config.LineTypeTailscale {
		return append(fields, formField{Label: "出口节点（可留空）", Value: l.TailscaleExitNode}, formField{Label: "MagicDNS 与节点路由", Choices: []string{"关闭", "开启"}, Selected: map[bool]int{true: 1}[l.TailscaleMagicDNS]})
	}
	host, port, extra := l.TrojanServer, l.TrojanPort, l.TrojanSNI
	switch k {
	case config.LineTypeAnyTLS:
		host, port, extra = l.AnyTLSServer, l.AnyTLSPort, l.AnyTLSSNI
	case config.LineTypeShadowsocks:
		host, port = l.SSServer, l.SSPort
	case config.LineTypeVMess:
		host, port, extra = l.VMessServer, l.VMessPort, strconv.Itoa(l.VMessAltID)
	}
	if port == 0 {
		port = 443
	}
	key := "密码"
	if k == config.LineTypeVMess {
		key = "UUID"
	}
	if l.ID != "" {
		key += "（留空保留原值）"
	}
	fields = append(fields, formField{Label: "服务器", Value: host}, formField{Label: "端口", Value: strconv.Itoa(port)}, formField{Label: key, Secret: true})
	detail := formField{Label: "TLS 服务器名称（可留空）", Value: extra}
	if k == config.LineTypeVMess {
		detail.Label = "Alter ID"
	}
	if k == config.LineTypeShadowsocks {
		detail = formField{Label: "加密方式", Choices: ssMethods, Selected: max(0, slices.Index(ssMethods, l.SSMethod))}
	}
	return append(fields, detail)
}
func setEndpoint(l *config.Line, f []formField) error {
	if !editableEndpoint(l.Type) || len(f) != len(endpointFields(l.Type, *l)) {
		return editInvalid
	}
	l.Name = strings.TrimSpace(f[0].Value)
	if !sourceNameValid(l.Name) {
		return errSourceName
	}
	if l.Type == config.LineTypeTailscale {
		l.TailscaleExitNode = strings.TrimSpace(f[1].Value)
		l.TailscaleMagicDNS = f[2].Selected == 1
		if l.TailscaleExitNode != "" && !validVPNServer(l.TailscaleExitNode) {
			return errors.New("请检查出口节点")
		}
		return nil
	}
	host := strings.TrimSpace(f[1].Value)
	port, e := strconv.Atoi(strings.TrimSpace(f[2].Value))
	if e != nil || port < 1 || port > 65535 || strings.Contains(host, ":") || !validVPNServer(host) {
		return errors.New("请检查服务器和端口")
	}
	extra := strings.TrimSpace(f[4].Value)
	key := f[3].Value
	if (l.Type == config.LineTypeTrojan || l.Type == config.LineTypeAnyTLS) && extra != "" && (strings.Contains(extra, ":") || !validVPNServer(extra)) {
		return errors.New("TLS 服务器名称无效")
	}
	switch l.Type {
	case config.LineTypeTrojan:
		l.TrojanServer, l.TrojanPort, l.TrojanSNI = host, port, extra
		if key != "" {
			l.TrojanPassword = key
		}
	case config.LineTypeAnyTLS:
		l.AnyTLSServer, l.AnyTLSPort, l.AnyTLSSNI = host, port, extra
		if key != "" {
			l.AnyTLSPassword = key
		}
	case config.LineTypeVMess:
		alt, err := strconv.Atoi(extra)
		if err != nil || alt < 0 || alt > 65535 {
			return errors.New("Alter ID 无效")
		}
		l.VMessServer, l.VMessPort, l.VMessAltID = host, port, alt
		if key != "" {
			l.VMessUUID = strings.TrimSpace(key)
		}
	case config.LineTypeShadowsocks:
		i := f[4].Selected
		if i < 0 || i >= len(ssMethods) {
			return editInvalid
		}
		l.SSServer, l.SSPort, l.SSMethod = host, port, ssMethods[i]
		if key != "" {
			l.SSPass = key
		}
		if i < 2 {
			v, e := base64.StdEncoding.DecodeString(l.SSPass)
			if e != nil || len(v) != 16*(i+1) {
				return errors.New("请核对所选加密方式对应的 Base64 密钥长度")
			}
		}
	}
	if !config.LineHasUsableOutbound(l) {
		return errors.New("请检查线路参数，密码或 UUID 无效")
	}
	return nil
}

// Patch only the owning local record. Never put projected identities or
// unmasked secrets in the list, dialog defaults or command line.
func editEndpoint(root editObject, p *config.Profile, src editSources, e catalogEdit) (string, error) {
	owner := src.EditingProfileID
	if e.id != "" {
		l := p.FindLine(e.id)
		if l == nil || !editableEndpoint(l.Type) || len(l.NativeOptions) > 0 {
			return "", errChanged
		}
		owner = l.IdentityProfileID
	}
	n := slices.IndexFunc(src.Profiles, func(r editRecord) bool { return r.ID == owner })
	if n < 0 || src.Profiles[n].Source != nil {
		return "", errors.New("请先选择本地配置来源")
	}
	var records []editObject
	var doc editObject
	var lines []json.RawMessage
	if json.Unmarshal(root["profiles"], &records) != nil || n >= len(records) || json.Unmarshal(records[n]["profile"], &doc) != nil || doc == nil {
		return "", editInvalid
	}
	if v := doc["lines"]; v != nil && json.Unmarshal(v, &lines) != nil {
		return "", editInvalid
	}
	l := config.Line{Type: e.protocol, ID: editNewID("line-"), Enabled: true}
	i := len(lines)
	if e.id != "" {
		for j, v := range lines {
			var current config.Line
			if json.Unmarshal(v, &current) != nil {
				return "", editInvalid
			}
			if current.ID == e.id {
				l = current
				i = j
				break
			}
		}
		if i == len(lines) {
			return "", errChanged
		}
	} else {
		lines = append(lines, nil)
	}
	switch e.op {
	case "endpointState":
		if e.id == "" || (!e.enabled && editReferenced(p, src.Profiles, e.id)) || e.enabled && !config.LineHasUsableOutbound(&l) {
			return "", errChanged
		}
		l.Enabled = e.enabled
	case "endpoint":
		if l.Type != e.protocol {
			return "", errChanged
		}
		before := endpointFields(l.Type, l)
		if err := setEndpoint(&l, e.fields); err != nil {
			return "", err
		}
		if e.id != "" && len(before) == 5 && e.fields[3].Value == "" {
			after := endpointFields(l.Type, l)
			if before[1].Value != after[1].Value || before[2].Value != after[2].Value || before[4].Value != after[4].Value || before[4].Selected != after[4].Selected {
				return "", errors.New("更换服务器或协议参数时请重新输入密码或 UUID")
			}
		}
	default:
		return "", editInvalid
	}
	// Preserve unrecognized source fields and only update the selected protocol.
	if e.id == "" {
		lines[i] = editJSON(l)
	} else {
		var before, after editObject
		if json.Unmarshal(lines[i], &before) != nil || json.Unmarshal(editJSON(l), &after) != nil {
			return "", editInvalid
		}
		if e.op == "endpointState" {
			before["enabled"] = editJSON(l.Enabled)
		} else {
			keys := map[config.LineType][]string{
				config.LineTypeTrojan:      {"trojan_server", "trojan_port", "trojan_password", "trojan_sni"},
				config.LineTypeAnyTLS:      {"anytls_server", "anytls_port", "anytls_password", "anytls_sni"},
				config.LineTypeShadowsocks: {"ss_server", "ss_port", "ss_password", "ss_method"},
				config.LineTypeVMess:       {"vmess_server", "vmess_port", "vmess_uuid", "vmess_alt_id"},
				config.LineTypeTailscale:   {"tailscale_exit_node", "tailscale_magic_dns"},
			}
			before["name"] = after["name"]
			for _, key := range keys[l.Type] {
				if value, ok := after[key]; ok {
					before[key] = value
				} else {
					delete(before, key)
				}
			}
		}
		lines[i] = editJSON(before)
	}
	doc["lines"] = editJSON(lines)
	records[n]["profile"] = editJSON(doc)
	root["profiles"] = editJSON(records)
	return checkedResources(root)
}

var errLineReferenced = errors.New("此线路仍被场景、线路组或规则下载使用，请先修改引用")

// Read and write the stored lines of one library record. Stored records
// never carry the runtime owner, so a copy cannot leak identity metadata.
func storedLines(records []editObject, n int) (editObject, []json.RawMessage, error) {
	var doc editObject
	var lines []json.RawMessage
	if n < 0 || n >= len(records) || json.Unmarshal(records[n]["profile"], &doc) != nil || doc == nil {
		return nil, nil, editInvalid
	}
	if v := doc["lines"]; v != nil && json.Unmarshal(v, &lines) != nil {
		return nil, nil, editInvalid
	}
	return doc, lines, nil
}
func storedLineIndex(lines []json.RawMessage, id string) int {
	return slices.IndexFunc(lines, func(raw json.RawMessage) bool {
		var key struct {
			ID string `json:"id"`
		}
		return json.Unmarshal(raw, &key) == nil && key.ID == id
	})
}

// copyLineName follows the Mac: name + suffix, then "suffix 2", "suffix 3"…
func copyLineName(name string, existing []string) string {
	base := name + " 副本"
	result := base
	for n := 2; slices.Contains(existing, result); n++ {
		result = base + " " + strconv.Itoa(n)
	}
	return result
}

// copyLine duplicates an AnyConnect or proxy line, local or subscribed, into
// the local editing source. Protocol parameters and their secrets are copied
// inside the library only. Saved AnyConnect credentials and runtime identity
// stay with the original; the local DPAPI account is per line, so the copy
// starts without one. Same source: right after the original; else appended.
func copyLine(root editObject, p *config.Profile, src editSources, e catalogEdit) (string, error) {
	line := p.FindLine(e.id)
	if e.id == "" || line == nil || !slices.Contains(lineKinds, line.Type) {
		return "", errChanged
	}
	dest := slices.IndexFunc(src.Profiles, func(r editRecord) bool { return r.ID == src.EditingProfileID })
	if dest < 0 || src.Profiles[dest].Source != nil {
		return "", errors.New("请先选择本地配置来源")
	}
	from := slices.IndexFunc(src.Profiles, func(r editRecord) bool { return r.ID == line.IdentityProfileID })
	var records []editObject
	if json.Unmarshal(root["profiles"], &records) != nil || len(records) != len(src.Profiles) {
		return "", editInvalid
	}
	_, origin, err := storedLines(records, from)
	if err != nil {
		return "", errChanged
	}
	i := storedLineIndex(origin, e.id)
	if i < 0 {
		return "", errChanged
	}
	doc, lines, err := storedLines(records, dest)
	if err != nil {
		return "", err
	}
	var copied editObject
	if json.Unmarshal(origin[i], &copied) != nil || copied == nil {
		return "", editInvalid
	}
	for _, k := range []string{"identity_profile_id", "identity_hostname", "vpn_username", "vpn_password", "tailscale_auth_key", "verified"} {
		delete(copied, k)
	}
	prefix := "line-"
	if line.Type == config.LineTypeVPN {
		prefix = "vpn-"
	}
	names := make([]string, 0, len(p.Lines))
	for _, l := range p.Lines {
		names = append(names, l.Name)
	}
	copied["id"] = editJSON(editNewID(prefix))
	copied["name"] = editJSON(copyLineName(line.Name, names))
	at := len(lines)
	if from == dest {
		at = i + 1
	}
	lines = slices.Insert(lines, at, editJSON(copied))
	doc["lines"] = editJSON(lines)
	records[dest]["profile"] = editJSON(doc)
	root["profiles"] = editJSON(records)
	return checkedResources(root)
}

// removeEndpoint deletes a self-built proxy line. AnyConnect keeps its own
// removeVPN path, which also refuses lines with saved library credentials.
func removeEndpoint(root editObject, p *config.Profile, src editSources, e catalogEdit) (string, error) {
	line := p.FindLine(e.id)
	if e.id == "" || line == nil || line.ID == "direct" || line.Type == config.LineTypeDirect || line.Type == config.LineTypeVPN || line.IsGroup() {
		return "", errChanged
	}
	owner := slices.IndexFunc(src.Profiles, func(r editRecord) bool { return r.ID == line.IdentityProfileID })
	if owner < 0 {
		return "", errChanged
	}
	if src.Profiles[owner].Source != nil {
		return "", errors.New("订阅线路不可删除")
	}
	if editReferenced(p, src.Profiles, e.id) {
		return "", errLineReferenced
	}
	var records []editObject
	if json.Unmarshal(root["profiles"], &records) != nil || len(records) != len(src.Profiles) {
		return "", editInvalid
	}
	doc, lines, err := storedLines(records, owner)
	if err != nil {
		return "", err
	}
	i := storedLineIndex(lines, e.id)
	if i < 0 {
		return "", errChanged
	}
	doc["lines"] = editJSON(slices.Delete(lines, i, i+1))
	records[owner]["profile"] = editJSON(doc)
	root["profiles"] = editJSON(records)
	return checkedResources(root)
}
