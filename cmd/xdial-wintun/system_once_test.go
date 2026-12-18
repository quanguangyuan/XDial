package main

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
	"sslcon/session"
)

// A filtered, identically named second scene must select a different VPN
// and a different /32, even though both scenes have one candidate address.
func oneSessionPayload(t *testing.T, endpoint string, target, other netip.Prefix) string {
	t.Helper()
	p := scopedFixture()
	p.RuleSets[0].CIDRs = []string{other.String()}
	p.RuleSets[1].CIDRs = []string{target.String()}
	p.Scenarios[0].Name = "Office"
	p.Scenarios[0].DefaultLineID = "direct"
	p.Scenarios[0].Bindings = []config.RuleBinding{{RuleSetID: "first", LineID: "one"}}
	p.Lines = append(p.Lines, config.Line{ID: "two", Name: "Temporary", Type: config.LineTypeVPN, Enabled: true, VPNServer: endpoint})
	p.Scenarios = append(p.Scenarios, config.Scenario{ID: "alternate", Name: "Office", DefaultLineID: "direct", Bindings: []config.RuleBinding{{RuleSetID: "second", LineID: "two"}}})
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := config.NewProfileLibrary(string(data))
	if err != nil {
		t.Fatal(err)
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	c.automatic = true
	before := c.systemSelection(false)
	lines := filterNumberedRows(c.settingsRows(settingsLines), "Temporary", nil, false)
	if len(lines) != 1 {
		t.Fatal("missing temporary line")
	}
	pin, ok := c.sceneLine(lines[0])
	if !ok || pin.id != "two" {
		t.Fatal("wrong line restriction")
	}
	search := sceneSearch{line: pin}
	read := func() (string, error) { return lib, nil }
	scenes := c.settingsRows(settingsScenes)
	if rows, _, _ := search.filter(c, scenes, "ip=10.253.255.240/29", read); len(rows) != 1 || rows[0].ordinal != 2 {
		t.Fatal("line filter included the saved VPN")
	}
	both := "ip=" + target.Addr().String() + "," + other.Addr().String()
	if rows, _, _ := search.filter(c, scenes, both+" 覆盖=全部", read); len(rows) != 0 {
		t.Fatal("partial match accepted as full")
	}
	if rows, _, _ := search.filter(c, scenes, both, read); len(rows) != 1 || rows[0].ordinal != 2 {
		t.Fatal("lost partial match")
	}
	t.Log("F10 multi-target search distinguished partial and full coverage")
	rows, input, _ := search.filter(c, scenes, "ip="+target.Addr().String(), read)
	if len(rows) != 1 || rows[0].ordinal != 2 || input != target.Addr().String() {
		t.Fatal("missing alternate row")
	}
	located, ok := c.settingsSceneVPN(rows[0])
	if !ok || located.id != pin.id || located.ordinal != pin.ordinal || c.scenes[rows[0].ordinal-1].defaultID != "direct" {
		t.Fatal("scene lookup did not follow the VPN binding")
	}
	t.Log("F10 scene lookup verified the original VPN line with a Direct default")
	r, err := c.reviewSceneLogin(rows[0], lib)
	if err != nil || !r.once || !r.permits(r.selection, true) || r.permits(r.selection, false) || r.selection.line != "two" || r.selection.server != endpoint {
		t.Fatal("wrong F10 review", err)
	}
	pair, err := r.checkedScene(c, rows[0], lib)
	if err != nil || pair.changes == nil || pair.changes.view("").added != target.String() || pair.changes.view("").removed != other.String() {
		t.Fatal("review differs from preview", err)
	}
	if diff := pair.changes.view(strings.TrimPrefix(both, "ip=")); diff.switched != "无" || diff.direction != "" || diff.added != target.String() || diff.removed != other.String() {
		t.Fatal("disjoint VPN candidates marked as switching lines", diff)
	}
	t.Log("F10 disjoint VPN candidates verified no line change")
	report, err := pair.mappingReport(c, lib, input)
	if err != nil || !strings.Contains(report, "所选 · F2 #2") || !strings.Contains(report, "F6 #1 → F3 #") || !strings.Contains(report, "F8 #2") || !strings.Contains(report, "默认出口（未命中映射）") || strings.Contains(report, endpoint) {
		t.Fatal("wrong F10 binding report", err)
	}
	t.Log("F10 binding report verified the alternate mapping and saved default")
	summary, err := pair.mappingReport(c, lib, "10.253.255.240/29,"+input)
	if err != nil || strings.Count(summary, "共 8 个地址") != 2 || strings.Count(summary, "默认出口 → 直连 · 7 个地址") != 2 || strings.Count(summary, "1 个地址 · F8 #") != 2 {
		t.Fatal("wrong aggregate mapping totals", err)
	}
	t.Log("F10 mapping totals verified one bound and seven default addresses per scene")
	ranges, err := pair.selected.program.ranges()
	if err != nil {
		t.Fatal(err)
	}
	v := ranges.view("10.253.255.240/29")
	if v.vpn != target.String() || v.direct != "10.253.255.240/32\r\n10.253.255.242/31\r\n10.253.255.244/30" || v.directTitle != "直连 · 7 个地址" {
		t.Fatal("wrong scoped split", v)
	}
	t.Log("F10 selected scene preview verified one VPN and seven direct addresses")
	if !c.automatic || before != c.systemSelection(false) || before.line != "one" || c.checkSnapshot(lib) != nil {
		t.Fatal("changed saved scenario")
	}
	t.Log("F10 VPN line and target matched only the alternate scene")
	return r.payload
}

func TestSystemOneSessionPayload(t *testing.T) {
	target := netip.MustParsePrefix("10.253.255.241/32")
	other := netip.MustParsePrefix("10.253.255.242/32")
	const endpoint = "127.0.0.1:8443"
	record, err := encodeGateway(oneSessionPayload(t, endpoint, target, other))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := record.decode()
	if err != nil {
		t.Fatal(err)
	}
	host, scope, err := parseGateway(raw)
	if err != nil || host != endpoint || len(scope) != 1 || scope[0] != target {
		t.Fatal("worker received wrong scope", err)
	}
	s := &session.ConnSession{MTU: 1399, VPNAddress: "10.253.255.240", DNS: []string{other.Addr().String(), target.Addr().String()}, SplitInclude: []string{"10.253.255.240/29"}}
	plan, err := planSystemScope(s, netip.MustParseAddr("127.0.0.1"), nil, scope)
	if err != nil || len(plan.dns) != 1 || plan.dns[0] != target.Addr() || plan.routeList() != target.String() || plan.excludedBy(other.Addr()) != outsideScene {
		t.Fatal("unexpected route or DNS scope", err)
	}
	s.DNS = s.DNS[:1]
	if _, err = planSystemScope(s, netip.MustParseAddr("127.0.0.1"), nil, scope); err == nil {
		t.Fatal("accepted DNS outside the selected scene")
	}
}
