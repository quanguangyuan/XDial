package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/kafeifei/xdial/core/config"
)

const packetMarker = "+scene:"

var errPacketRules = func() error {
	if employeeProfile == "" {
		return errors.New("当前场景或规则集无法加载，请检查场景规则和网络。")
	}
	return errors.New("当前场景或随包规则无法加载，请检查场景和员工版安装包。")
}()

func packetRequest(sel systemSelection) string {
	return fmt.Sprintf("%s%x:%s", packetMarker, sel.revision, sel.server)
}
func packetServer(slot, body string) (string, error) {
	digest, host, ok := strings.Cut(strings.TrimPrefix(body, packetMarker), ":")
	if !ok || !validSlot(slot) || !validSlot(digest) || !validVPNServer(host) {
		return "", errChanged
	}
	return host, nil
}

// Keep network inputs and rule contents out of the gateway mapping. The worker
// reopens the exact reviewed library, restricting it to direct and one VPN.
func packetProfile(lib string, sel systemSelection) (string, error) {
	c, e := projectLibrary(lib)
	if e != nil || sel != c.systemSelection(false) || sel.server == "" {
		return "", errChanged
	}
	raw, e := config.ProfileLibraryRuntime(lib)
	if e != nil {
		return "", errLibrary
	}
	p, e := config.ParseRuntimeProfile([]byte(raw))
	if e != nil {
		return "", errLibrary
	}
	sc := p.ActiveScenario()
	if sc == nil || sc.ID != sel.scene || sc.DefaultSubscriptionID != "" || len(p.Subscriptions) != 0 {
		return "", errSceneUnsupported
	}
	allowed := func(id string) bool {
		if id == "direct" || id == sel.line {
			return true
		}
		l := p.FindLine(id)
		return l != nil && l.Enabled && editableEndpoint(l.Type) && l.Type != config.LineTypeTailscale && !l.AllowInsecure && len(l.NativeOptions) == 0 && config.LineHasUsableOutbound(l)
	}
	if !allowed(sc.DefaultLineID) {
		return "", errSceneUnsupported
	}
	for _, b := range sc.Bindings {
		if !allowed(b.LineID) || b.SubscriptionID != "" {
			return "", errSceneUnsupported
		}
	}
	// Check and compile only what this scene can route to. An unrelated
	// group, proxy or rule set elsewhere in the library must neither block
	// the connection nor enter the packet engine.
	lines := map[string]bool{sc.DefaultLineID: true, sel.line: true}
	rules := map[string]bool{}
	for _, b := range sc.Bindings {
		lines[b.LineID] = true
		rules[b.RuleSetID] = true
	}
	scoped := config.Profile{ID: p.ID, ActiveScenarioID: sc.ID, Scenarios: []config.Scenario{*sc}, Lines: []config.Line{}, RuleSets: []config.RuleSet{}}
	for _, l := range p.Lines {
		if !lines[l.ID] {
			continue
		}
		if l.Type != config.LineTypeVPN && l.Type != config.LineTypeDirect && !editableEndpoint(l.Type) {
			return "", errSceneUnsupported
		}
		scoped.Lines = append(scoped.Lines, l)
	}
	for _, r := range p.RuleSets {
		if !rules[r.ID] {
			continue
		}
		if len(r.NativeRule) != 0 || len(r.Conditions) != 0 || (r.Type != config.RuleSetTypeManual && r.Type != config.RuleSetTypeURL) {
			return "", errSceneUnsupported
		}
		// The Windows worker fetches missing URL rule sets directly; a fetch
		// Line would otherwise pull an unrelated outbound into the engine.
		r.FetchLineID = ""
		scoped.RuleSets = append(scoped.RuleSets, r)
	}
	out, e := json.Marshal(scoped)
	if e != nil {
		return "", errLibrary
	}
	if _, e = config.ParseRuntimeProfile(out); e != nil {
		return "", errSceneUnsupported
	}
	return string(out), nil
}
func validatePacket(raw string) error {
	dir, e := os.MkdirTemp("", "xdial-rules-")
	if e != nil {
		return errPacketRules
	}
	defer os.RemoveAll(dir)
	_, e = compilePacket(raw, dir, "XDial-Check", []string{"192.0.2.53"}, 1400, employeeRules)
	if e != nil {
		return errPacketRules
	}
	return nil
}

func reviewedPacket(lib, slot, payload string) (string, error) {
	c, err := projectLibrary(lib)
	sel := c.systemSelection(false)
	if err != nil || slot != accountSlot(editionName(), sel) || payload != packetRequest(sel) {
		return "", errChanged
	}
	return packetProfile(lib, sel)
}
