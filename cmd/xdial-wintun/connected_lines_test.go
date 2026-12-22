package main

import (
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

func TestConnectedLines(t *testing.T) {
	p := &config.Profile{
		Lines: []config.Line{
			{ID: "vpn", Name: "公司 VPN", Type: config.LineTypeVPN, Enabled: true},
			{ID: "hk", Name: "香港", Type: config.LineTypeTrojan, Enabled: true},
			{ID: "pick", Name: "选择", Type: config.LineTypeSelector, Enabled: true, GroupMembers: []string{"hk"}},
			{ID: "off", Name: "停用", Type: config.LineTypeTrojan},
		},
		Scenarios:        []config.Scenario{{ID: "s", DefaultLineID: "direct", Bindings: []config.RuleBinding{{LineID: "vpn"}, {LineID: "pick"}, {LineID: "off"}, {LineID: "vpn"}}}},
		ActiveScenarioID: "s",
	}
	got := connectedLines(p)
	if len(got) != 3 || got[0].tag != "direct" || got[0].name != "直连" || got[1].tag != "vpn" || got[2].tag != "proxy-hk" || len(got[2].via) != 1 || got[2].via[0] != "pick" {
		t.Fatalf("%+v", got)
	}
}

func TestPanelRoutes(t *testing.T) {
	c := catalog{}
	c.lines = []lineRow{{id: "vpn", name: "公司 VPN"}}
	c.rules = []ruleRow{{id: "a", name: "内网", enabled: true}, {id: "b", name: "停用", enabled: false}}
	c.mappings = map[string]mappingRow{"s": {bindings: []bindingRow{{rule: "a", line: "vpn"}, {rule: "b", line: "vpn"}}}}
	got := c.panelRoutes(sceneRow{id: "s"}, func(id string) string { return id + " ms" })
	if len(got) != 1 || got[0].rule != "内网" || got[0].line != "公司 VPN" || got[0].latency != "vpn ms" {
		t.Fatalf("%+v", got)
	}
}
