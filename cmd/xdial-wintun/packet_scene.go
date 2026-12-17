package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/libbox"
)

const packetMarker = "+scene:"

var errPacketRules = errors.New("当前场景或随包规则无法加载，请检查场景和员工版安装包。")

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
	for _, l := range p.Lines {
		if l.Type != config.LineTypeVPN && l.Type != config.LineTypeDirect && !editableEndpoint(l.Type) {
			return "", errSceneUnsupported
		}
	}
	for _, r := range p.RuleSets {
		if len(r.NativeRule) != 0 || len(r.Conditions) != 0 || (r.Type != config.RuleSetTypeManual && r.Type != config.RuleSetTypeURL) {
			return "", errSceneUnsupported
		}
	}
	return raw, nil
}
func compilePacket(raw, dir, name string, dns []string, mtu int, resources map[string]string) (string, error) {
	data := make(map[string][]byte)
	for u, encoded := range resources {
		v, e := base64.StdEncoding.DecodeString(encoded)
		if e != nil {
			return "", errPacketRules
		}
		data[u] = v
	}
	generated, e := libbox.CompileWintunPacket(raw, dir, name, mtu, dns, data)
	if e != nil {
		return "", errPacketRules
	}
	return generated, nil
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
