package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kafeifei/xdial/core/config"
)

type catalogEdit struct {
	fields                       []formField
	protocol                     config.LineType
	autoConsent                  bool
	groupIntervals               map[string]intervalState
	groupSlots                   map[string]groupSlot
	sceneDefaults                map[string]string
	sceneBindings                map[string][]bindingTarget
	targetSourceID               string
	targetGroupID                string
	targetSceneID                string
	ruleIDs                      []string
	bindingTargets               []bindingTarget
	timing                       groupTiming
	memberIDs                    []string
	ssids, regions               string
	domains, networks            string
	op, id, name, server, lineID string
	enabled, invert              bool
	automaticGroup               bool
	keepSelection                bool // create a scene without changing the active scene or automatic mode
	ruleID                       string
	previousLineID               string
	index, toIndex               int
	toMember                     string
	// iconSet writes icon (a Mac catalog key, "" for automatic) on op "scene".
	iconSet bool
	icon    string
}

// validVPNServer accepts ASCII hostnames and canonical dotted IPv4 only.
func validVPNServer(s string) bool {
	host, port, hasPort := strings.Cut(s, ":")
	if hasPort {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 || len(port) > 5 {
			return false
		}
	}
	if host == "" || len(host) > 253 {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Is4()
	}
	// Do not let a malformed numeric address fall through as a hostname.
	numeric := true
	for label := range strings.SplitSeq(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if c >= '0' && c <= '9' {
				continue
			}
			if c != '-' && !(c >= 'A' && c <= 'Z') && !(c >= 'a' && c <= 'z') {
				return false
			}
		}
		// Legacy numeric forms such as 127.1 and 0x7f000001 are ambiguous
		// on Windows. A DNS name must have at least one nonnumeric label.
		if strings.Trim(label, "0123456789") != "" {
			hexIP := len(label) > 2 && (label[:2] == "0x" || label[:2] == "0X") &&
				strings.Trim(label[2:], "0123456789abcdefABCDEF") == ""
			if !hexIP {
				numeric = false
			}
		}
	}
	return !numeric
}

type editObject map[string]json.RawMessage

type editRecord struct {
	Name    string
	Profile struct {
		Lines []struct{ ID string } `json:"lines"`
		Rules []struct{ ID string } `json:"rule_sets"`
	}
	ID     string `json:"id"`
	Source *struct {
		FetchLineID string `json:"fetchLineID"`
	} `json:"source"`
}

type editSources struct {
	RuntimeMetadata struct {
		AutoConsent bool            `json:"wintun_auto_consent"`
		Automatic   bool            `json:"mobile_automatic"`
		Regions     json.RawMessage `json:"wintun_region_scenarios"`
	}
	GroupSources map[string]struct {
		ProfileID      string
		FollowsMembers bool
	}
	EditingProfileID string            `json:"editingProfileID"`
	Profiles         []editRecord      `json:"profiles"`
	ScenarioSources  map[string]string `json:"scenarioSources"`
}

// Only marshal JSON primitives and subtrees from the validated document.
func editJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func editNewID(prefix string) string {
	var id [16]byte
	rand.Read(id[:])
	return prefix + hex.EncodeToString(id[:])
}

var errSourceName = errors.New("请填写来源名称，不能含控制符或隐藏格式字符")

func sourceNameValid(name string) bool {
	return utf8.ValidString(name) && strings.TrimSpace(name) != "" && strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) < 0
}

var editInvalid = errors.New("配置库无效，无法编辑")

// editLibrary returns a complete library, which may contain secrets. Never
// include the document, user input or the core's diagnostics in UI errors.
func editLibrary(lib string, edit catalogEdit) (string, error) {
	runtime, err := config.ProfileLibraryRuntime(lib)
	if err != nil {
		return "", editInvalid
	}
	var root, draft editObject
	var p config.Profile
	var sources editSources
	if json.Unmarshal([]byte(lib), &root) != nil || json.Unmarshal([]byte(lib), &sources) != nil ||
		json.Unmarshal([]byte(runtime), &draft) != nil || json.Unmarshal([]byte(runtime), &p) != nil {
		return "", editInvalid
	}
	if edit.op == "scene" || edit.op == "copyScene" || edit.op == "vpn" || edit.op == "group" || edit.op == "groupFromLines" || edit.op == "copyGroup" || edit.op == "copyGroupSelection" || edit.op == "manualRule" || edit.op == "copyRule" {
		if !utf8.ValidString(edit.name) || strings.IndexFunc(edit.name, unicode.IsControl) >= 0 {
			return "", errors.New("名称含无效字符")
		}
		edit.name = strings.TrimSpace(edit.name)
		if edit.name == "" {
			return "", errors.New("请填写名称")
		}
	}
	// Stage the editor switch before deriving runtime ownership. The caller
	// saves only the final library, so invalid input cannot change the editor.
	if edit.targetSourceID != "" {
		if edit.index < 0 || edit.index >= len(sources.Profiles) {
			return "", errChanged
		}
		dest := sources.Profiles[edit.index]
		if dest.ID != edit.targetSourceID || dest.Source != nil {
			return "", errChanged
		}
		if edit.op == "copyRule" {
			// Copies never switch the editor. Read from the original local owner.
			return editManualRule(root, &p, sources, edit)
		}
		if edit.id != "" || (edit.op != "vpn" && edit.op != "manualRule") {
			return "", errChanged
		}
		if dest.ID != sources.EditingProfileID {
			root["editingProfileID"] = editJSON(dest.ID)
			edit.targetSourceID = ""
			return editLibrary(string(editJSON(root)), edit)
		}
	}
	apply := config.ApplyProfileLibraryRuntime
	switch edit.op {
	case "endpoint", "endpointState":
		return editEndpoint(root, &p, sources, edit)
	case "copyLine":
		return copyLine(root, &p, sources, edit)
	case "removeEndpoint":
		return removeEndpoint(root, &p, sources, edit)
	case "defaultOutlets":
		return updateSceneDefaults(root, &p, sources, edit)
	case "ruleOutlets", "lineOutlets":
		return updateRuleOutlets(root, &p, sources, edit)
	case "createSource":
		if edit.id == "" || edit.id != sources.EditingProfileID || edit.index != len(sources.Profiles) {
			return "", errChanged
		}
		if !sourceNameValid(edit.name) {
			return "", errSourceName
		}
		// A blank local source has no subscription, import baseline or templates.
		// The shared direct line stays global. Append and select in a single save.
		var rows []json.RawMessage
		if json.Unmarshal(root["profiles"], &rows) != nil || len(rows) != edit.index {
			return "", editInvalid
		}
		id := editNewID("local-")
		profile := editObject{"profile_id": editJSON(id), "lines": json.RawMessage("[]"), "rule_sets": json.RawMessage("[]")}
		rec := editObject{"id": editJSON(id), "name": editJSON(strings.TrimSpace(edit.name)), "profile": editJSON(profile)}
		root["profiles"] = editJSON(append(rows, editJSON(rec)))
		root["editingProfileID"] = editJSON(id)
		return checkedResources(root)
	case "renameSource":
		if edit.id == "" || edit.id != sources.EditingProfileID || edit.index < 0 || edit.index >= len(sources.Profiles) {
			return "", errChanged
		}
		rec := sources.Profiles[edit.index]
		if rec.ID != edit.id || rec.Source != nil {
			return "", errChanged
		}
		if !sourceNameValid(edit.name) {
			return "", errSourceName
		}
		name := strings.TrimSpace(edit.name)
		if name == safeLabel(rec.Name) {
			return lib, nil
		}
		// Preserve the import baseline, resource IDs and unknown record fields.
		var rows []json.RawMessage
		var row editObject
		if json.Unmarshal(root["profiles"], &rows) != nil || len(rows) != len(sources.Profiles) || json.Unmarshal(rows[edit.index], &row) != nil || row == nil {
			return "", editInvalid
		}
		row["name"] = editJSON(name)
		rows[edit.index] = editJSON(row)
		root["profiles"] = editJSON(rows)
		return checkedResources(root)
	case "selectSource":
		if edit.id == "" || edit.id == sources.EditingProfileID || edit.index < 0 || edit.index >= len(sources.Profiles) || sources.Profiles[edit.index].ID != edit.id {
			return "", errChanged
		}
		// Change only the editor. Keep opaque library and record extensions.
		root["editingProfileID"] = editJSON(edit.id)
		return checkedResources(root)
	case "sceneUp", "sceneDown":
		return moveScene(root, &p, sources, edit)
	case "copyScene":
		return copyScene(root, sources, edit)
	case "activation":
		return editActivation(root, &p, sources, edit)
	case "automatic":
		return automaticSelection(lib, root, draft, &p, sources, edit)
	case "manualRule", "removeRule", "copyRule":
		return editManualRule(root, &p, sources, edit)
	case "group", "groupFromLines", "copyGroup", "copyGroupSelection", "groupTiming", "removeGroup", "addMember", "addMembers", "removeMember", "removeMembers", "memberUp", "memberDown", "moveMember", "moveMembers", "replaceMember", "chooseMember":
		return updateGroup(root, &p, sources, edit)
	case "groupIntervals":
		return updateGroupIntervals(root, &p, edit)
	case "replaceAcrossGroups", "removeAcrossGroups", "fixAcrossGroups", "automaticGroups":
		return editAcrossGroups(root, &p, sources, edit)
	case "transferMembers":
		// Stage both validated edits in memory. The caller receives one final
		// library or an error, never a partially changed source group.
		from := p.FindLine(edit.id)
		if edit.id == edit.targetGroupID || edit.targetGroupID == "" || from == nil || !from.IsGroup() || !validGroupSelection(&p, from.GroupMembers, edit.memberIDs) {
			return "", errChanged
		}
		staged, err := updateGroup(root, &p, sources, catalogEdit{op: "removeMembers", id: edit.id, memberIDs: edit.memberIDs})
		if err != nil {
			return "", err
		}
		return editLibrary(staged, catalogEdit{op: "addMembers", id: edit.targetGroupID, memberIDs: edit.memberIDs})
	case "select", "scene", "removeScene", "defaultOutlet", "addBinding", "addBindings", "setBinding", "setBindings", "removeBindings", "removeBinding", "bindingUp", "bindingDown", "moveBinding", "reorderBindings":
		if edit.op == "select" {
			apply = config.ApplyProfileLibrarySelection
		} else if edit.id != "" && sources.remote(sources.ScenarioSources[edit.id]) {
			return "", errors.New("订阅场景不可修改")
		}
		if edit.op != "select" && edit.op != "scene" && edit.op != "removeScene" {
			return updateMapping(root, &p, edit)
		}
		if err := editScene(draft, &p, edit); err != nil {
			return "", err
		}
	case "vpn", "removeVPN", "vpnState":
		if edit.op == "vpnState" {
			// A status change only owns the enabled bit. Never round-trip a
			// sanitized display name or accept a replacement server here.
			l := p.FindLine(edit.id)
			if edit.id == "" || l == nil || l.Enabled == edit.enabled || (edit.enabled && (l.AllowInsecure || !validVPNServer(l.VPNServer))) {
				return "", errChanged
			}
			edit.server = l.VPNServer
		}
		ownerIndex, err := editVPNOwner(&p, sources, edit)
		if err != nil {
			return "", err
		}
		if err := editVPN(root, draft, ownerIndex, edit); err != nil {
			return "", err
		}
	default:
		return "", errors.New("不支持的编辑操作")
	}
	// The core redistributes all resources, synthesizing Direct and dropping
	// unknown envelope fields. Commit only the fields this operation owns.
	applied, err := apply(lib, string(editJSON(draft)))
	if err != nil {
		return "", errors.New("配置变更无效，请检查后重试")
	}
	var result editObject
	if json.Unmarshal([]byte(applied), &result) != nil {
		return "", editInvalid
	}
	if edit.op == "scene" || edit.op == "removeScene" {
		root["scenarios"] = result["scenarios"]
	}
	if edit.op == "removeScene" {
		if err := removeRegions(root, edit.id); err != nil {
			return "", err
		}
	}
	if _, mapped := sources.ScenarioSources[edit.id]; edit.op == "removeScene" && mapped {
		delete(sources.ScenarioSources, edit.id)
		root["scenarioSources"] = editJSON(sources.ScenarioSources)
	}
	if edit.op == "select" || (edit.op == "scene" && edit.id == "" && !edit.keepSelection) {
		root["activeScenarioID"] = result["activeScenarioID"]
		var metadata editObject
		if raw := root["runtimeMetadata"]; raw != nil && json.Unmarshal(raw, &metadata) != nil {
			return "", editInvalid
		}
		if metadata == nil {
			metadata = editObject{}
		}
		delete(metadata, "wintun_auto_consent")
		metadata["mobile_automatic"] = draft["mobile_automatic"]
		root["runtimeMetadata"] = editJSON(metadata)
	}
	out := string(editJSON(root))
	if _, err := config.ProfileLibraryRuntime(out); err != nil {
		return "", editInvalid
	}
	return out, nil
}

func editScene(draft editObject, p *config.Profile, edit catalogEdit) error {
	i := slices.IndexFunc(p.Scenarios, func(s config.Scenario) bool { return s.ID == edit.id })
	creating := edit.op == "scene" && edit.id == ""
	if i < 0 && !creating {
		return errors.New("场景不存在")
	}
	if edit.keepSelection && (!creating || p.ActiveScenario() == nil) {
		return errChanged
	}
	if creating {
		edit.id = editNewID("scene-")
	}
	if edit.op == "select" || (creating && !edit.keepSelection) {
		draft["active_scenario_id"] = editJSON(edit.id)
		draft["mobile_automatic"] = json.RawMessage("false")
		if edit.op == "select" {
			return nil
		}
	}
	var scenes []editObject
	if json.Unmarshal(draft["scenarios"], &scenes) != nil {
		return editInvalid
	}
	if edit.op == "removeScene" {
		if edit.id == p.ActiveScenarioID {
			return errors.New("不能删除当前场景")
		}
		scenes = slices.Delete(scenes, i, i+1)
	} else {
		if !creating && edit.previousLineID != "" && edit.previousLineID != p.Scenarios[i].DefaultLineID {
			return errChanged
		}
		changeLine := creating || edit.lineID != p.Scenarios[i].DefaultLineID
		if changeLine && !creating && p.Scenarios[i].DefaultSubscriptionID != "" {
			return errors.New("订阅默认出口仅可查看")
		}
		if changeLine && !selectable(p.FindLine(edit.lineID)) {
			return errors.New("请选择已启用的默认线路")
		}
		if creating {
			i = len(scenes)
			scenes = append(scenes, editObject{"id": editJSON(edit.id), "bindings": json.RawMessage("[]")})
		}
		// A displayed name can be sanitized. Leave the stored name intact
		// when the user only changes the outlet.
		if creating || edit.name != safeLabel(p.Scenarios[i].Name) {
			scenes[i]["name"] = editJSON(edit.name)
		}
		if changeLine {
			scenes[i]["default_line_id"] = editJSON(edit.lineID)
		}
		// The same "icon" field as the Mac library. Automatic removes it.
		if edit.iconSet {
			if !validSceneIconKey(edit.icon) {
				return errChanged
			}
			if edit.icon == "" {
				delete(scenes[i], "icon")
			} else {
				scenes[i]["icon"] = editJSON(edit.icon)
			}
		}
	}
	draft["scenarios"] = editJSON(scenes)
	return nil
}

func editVPNOwner(p *config.Profile, sources editSources, edit catalogEdit) (int, error) {
	owner := sources.EditingProfileID
	if edit.id != "" {
		line := p.FindLine(edit.id)
		if line == nil || line.ID == "direct" || line.Type != config.LineTypeVPN {
			return -1, errors.New("请选择有效的 VPN 线路")
		}
		owner = line.IdentityProfileID
		if line.VPNUsername != "" || line.VPNPassword != "" {
			if edit.op == "removeVPN" {
				return -1, errors.New("请先清除已存凭据")
			}
			if edit.server != line.VPNServer {
				return -1, errors.New("已存凭据，不能更换服务器")
			}
		}
		// An imported line can already be disabled while still referenced.
		// A rename leaves that state intact and must not require enabling it.
		renameDisabled := !line.Enabled && edit.server == line.VPNServer
		if edit.op == "removeVPN" && editReferenced(p, sources.Profiles, edit.id) {
			return -1, errLineReferenced
		}
		if !edit.enabled && !renameDisabled && editReferenced(p, sources.Profiles, edit.id) {
			return -1, errors.New("线路仍被引用，不能禁用或删除")
		}
	} else if edit.op == "removeVPN" {
		return -1, errors.New("请选择 VPN 线路")
	}
	ownerIndex := slices.IndexFunc(sources.Profiles, func(r editRecord) bool { return r.ID == owner })
	if ownerIndex < 0 || sources.Profiles[ownerIndex].Source != nil {
		return -1, errors.New("订阅来源不可修改")
	}
	if edit.op == "vpn" && !validVPNServer(edit.server) {
		return -1, errors.New("请填写有效的主机名或 IPv4 地址，可带端口")
	}
	return ownerIndex, nil
}

func editReferenced(p *config.Profile, records []editRecord, id string) bool {
	for _, r := range records {
		if r.Source != nil && r.Source.FetchLineID == id {
			return true
		}
	}
	for _, s := range p.Scenarios {
		if s.DefaultLineID == id {
			return true
		}
		for _, b := range s.Bindings {
			if b.LineID == id {
				return true
			}
		}
	}
	for _, l := range p.Lines {
		if l.GroupDefault == id || slices.Contains(l.GroupMembers, id) {
			return true
		}
	}
	return editRulesUse(p.RuleSets, id)
}

func editRulesUse(rules []config.RuleSet, id string) bool {
	for _, r := range rules {
		if r.FetchLineID == id || editRulesUse(r.Conditions, id) {
			return true
		}
	}
	return false
}

func editVPN(root, draft editObject, owner int, edit catalogEdit) error {
	var records []json.RawMessage
	var record, profile editObject
	if json.Unmarshal(root["profiles"], &records) != nil || owner < 0 || owner >= len(records) ||
		json.Unmarshal(records[owner], &record) != nil || json.Unmarshal(record["profile"], &profile) != nil || profile == nil {
		return editInvalid
	}
	id := edit.id
	if id == "" {
		id = editNewID("vpn-")
	}
	// Apply the same field changes in both views. Never copy projected
	// identity metadata into the encrypted source or rebuild sibling lines.
	for _, doc := range []editObject{draft, profile} {
		var lines []json.RawMessage
		if raw := doc["lines"]; raw != nil && json.Unmarshal(raw, &lines) != nil {
			return editInvalid
		}
		var line editObject
		i := len(lines)
		if edit.id == "" {
			line = editObject{"id": editJSON(id), "type": editJSON(config.LineTypeVPN)}
			lines = append(lines, nil)
		} else {
			i = slices.IndexFunc(lines, func(raw json.RawMessage) bool {
				var key struct {
					ID string `json:"id"`
				}
				return json.Unmarshal(raw, &key) == nil && key.ID == id
			})
			if i < 0 || json.Unmarshal(lines[i], &line) != nil || line == nil {
				return editInvalid
			}
		}
		if edit.op == "removeVPN" {
			lines = slices.Delete(lines, i, i+1)
		} else {
			if edit.op != "vpnState" {
				line["name"] = editJSON(edit.name)
				line["vpn_server"] = editJSON(edit.server)
			}
			line["enabled"] = editJSON(edit.enabled)
			lines[i] = editJSON(line)
		}
		doc["lines"] = editJSON(lines)
	}
	record["profile"] = editJSON(profile)
	records[owner] = editJSON(record)
	root["profiles"] = editJSON(records)
	return nil
}
