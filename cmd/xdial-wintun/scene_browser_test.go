package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestSceneBrowserEditOther(t *testing.T) {
	c, err := projectLibrary(editFixture)
	if err != nil {
		t.Fatal(err)
	}
	rows := c.sceneChoices()
	if len(rows) != 2 || !strings.Contains(rows[1].label, "Local") || !c.sceneAllowed("edit", "b") || c.sceneAllowed("remove", c.active) {
		t.Fatal(rows)
	}
	lib := editTestApply(t, editFixture, catalogEdit{op: "scene", id: rows[1].id, name: "Office", lineID: "free"})
	updated, err := projectLibrary(lib)
	if err != nil || updated.active != "a" || !updated.automatic || updated.scene("b").bindings != 1 || updated.scene("b").defaultID != "free" || !strings.Contains(lib, "futureBinding") || !strings.Contains(lib, "match_ssids") {
		t.Fatal("inactive edit changed runtime selection or bindings", err)
	}
	hits := filterMembers(updated.sceneChoices(), "OFFICE free", nil, false)
	if len(hits) != 1 || hits[0].ordinal != 2 || strings.Contains(fmt.Sprint(hits), "one.invalid") {
		t.Fatal(hits)
	}
}
func TestSceneBrowserSource(t *testing.T) {
	lib := strings.Replace(editFixture, "\"profiles\":[", "\"profiles\":["+editRemote+",", 1)
	lib = strings.Replace(lib, "\"b\":\"local\"", "\"b\":\"remote\"", 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	if !c.sceneAllowed("select", "b") || c.sceneAllowed("edit", "b") || c.sceneAllowed("remove", "b") || strings.Contains(fmt.Sprint(c.sceneChoices()), "SENSITIVE") {
		t.Fatal("subscription access")
	}
}

func routingSceneFixture(t *testing.T) (string, catalog) {
	t.Helper()
	lib := strings.Replace(editFixture, `"profiles":[`, `"profiles":[{"id":"west","name":"West","profile":{"profile_id":"west","lines":[]}},`, 1)
	lib = strings.Replace(lib, `"b":"local"`, `"b":"west"`, 1)
	lib = strings.Replace(lib, `"name":"B"`, `"name":"A"`, 1)
	c, err := projectLibrary(lib)
	if err != nil || len(c.scenes) != 2 || c.scenes[0].name != c.scenes[1].name {
		t.Fatal("same-name projection", err)
	}
	return lib, c
}

func TestSceneBrowserRouting(t *testing.T) {
	lib, c := routingSceneFixture(t)
	rows := filterMembers(c.sceneChoices(), "west DIRECT", nil, false)
	if len(rows) != 1 || rows[0].ordinal != 2 || rows[0].id != "b" {
		t.Fatal(rows)
	}
	edit := catalogEdit{op: "setBinding", id: rows[0].id, ruleID: "r", lineID: "free"}
	updated := editTestApply(t, lib, edit)
	after, err := projectLibrary(updated)
	if err != nil || after.active != "a" || !after.automatic || len(after.mappings["a"].bindings) != 0 || after.mappings["b"].bindings[0].line != "free" || !strings.Contains(updated, "futureBinding") {
		t.Fatal("wrong scene or selection changed", err)
	}
	remote := strings.Replace(lib, `"name":"West"`, `"name":"West","source":{"url":"https://source.invalid/SENSITIVE"}`, 1)
	subscribed, err := projectLibrary(remote)
	if err != nil || !subscribed.mappings["b"].remote || len(filterMembers(subscribed.sceneChoices(), "west 订阅只读", nil, false)) != 1 || strings.Contains(fmt.Sprint(subscribed.sceneChoices()), "SENSITIVE") {
		t.Fatal("subscription label", err)
	}
	editTestReject(t, remote, edit)
}

func TestSceneBrowserRemoval(t *testing.T) {
	lib, _ := routingSceneFixture(t)
	lib = editTestApply(t, lib, catalogEdit{op: "activation", id: "a", ssids: "Keep", regions: "JP"})
	lib = editTestApply(t, lib, catalogEdit{op: "activation", id: "b", ssids: "PrivateOne\nPrivateTwo", regions: "US,*"})
	lib = strings.Replace(lib, "PrivateOne", " Keep ", 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	body, ok := c.sceneRemovalSummary("b")
	if !ok || strings.Contains(body, "PrivateTwo") || strings.Contains(body, "Keep") || strings.Contains(body, "US") || strings.Contains(body, ".invalid") {
		t.Fatal("unsafe confirmation")
	}
	for _, want := range []string{"F2 第 2 项", "West", "1 条规则映射", "2 个不同的 Wi-Fi", "2 条地区条件", "兜底", "重复", "保留共享规则"} {
		if !strings.Contains(body, want) {
			t.Fatal(want, body)
		}
	}
	for _, id := range []string{"a", "missing", ""} {
		if _, ok := c.sceneRemovalSummary(id); ok {
			t.Fatal("invalid deletion")
		}
	}
	e := catalogEdit{op: "removeScene", id: "b"}
	out := editTestApply(t, lib, e)
	after, err := projectLibrary(out)
	if err != nil || after.active != "a" || !after.automatic || len(after.scenes) != 1 || after.scene("a").activation != (activationSummary{wifi: 1, regions: 1}) || len(after.rules) != len(c.rules) || len(after.lines) != len(c.lines) {
		t.Fatal("unrelated resources changed", err)
	}
	policy, err := after.policy(out)
	if err != nil || len(policy.regions) != 1 || policy.regions["JP"] != "a" {
		t.Fatal("region cleanup")
	}
	for _, tc := range []struct{ ssid, country, want string }{{"Keep", "", "a"}, {"", "JP", "a"}, {"PrivateTwo", "US", ""}, {"", "GB", ""}} {
		pick, err := policy.pick(tc.ssid, tc.country)
		if err != nil || pick.ID != tc.want {
			t.Fatal("unexpected selection after removal", err)
		}
	}
	m := c.mappings["b"]
	m.remote = true
	c.mappings["b"] = m
	if _, ok := c.sceneRemovalSummary("b"); ok {
		t.Fatal("subscription deletion")
	}
	invalid := strings.Replace(lib, `"JP":"a"`, `"JP":42`, 1)
	bad, err := projectLibrary(invalid)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := bad.sceneRemovalSummary("b"); ok {
		t.Fatal("invalid region table accepted")
	}
	editTestReject(t, invalid, e)
}

func TestSceneBrowserStructuredFilters(t *testing.T) {
	lib := editTestApply(t, routeFixture(t), catalogEdit{op: "addBinding", id: "a", ruleID: "one", lineID: "free"})
	lib = editTestApply(t, lib, catalogEdit{op: "defaultOutlet", id: "b", previousLineID: "direct", lineID: "g"})
	lib = strings.Replace(strings.Replace(lib, `"profiles":[`, `"profiles":[`+editRemote+",", 1), `"b":"local"`, `"b":"remote"`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	c.scenes[0].name = "Same"
	c.scenes[1].name = "Same"
	lines := map[string]string{}
	for i, l := range c.lines {
		lines[l.id] = fmt.Sprintf("#%d", i+1)
	}
	all := c.sceneChoices()
	for query, want := range map[string]string{
		"#1,2 来源=本地 默认=直连 VPN=可拨 映射=有 same":               "a",
		"来源=订阅 默认=组 vpn=无":                                "b",
		"默认=" + lines["direct"] + " vpn=" + lines["free"]: "a",
		"默认=" + lines["g"]:                                "b",
		"默认=selector 来源=订阅":                               "b",
		"来源=未知":                                           "", "VPN=不可拨": "", "默认=vpn": "", "#2 VPN=可拨": "", "one.invalid": "", "映射=无": "",
	} {
		got := c.filterScenes(all, query)
		if want == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].id != want || c.scenes[got[0].ordinal-1].id != want {
			t.Fatal(query, got)
		}
	}
	for i := range c.lines {
		if c.lines[i].id == "free" {
			c.lines[i].insecure = true
		}
	}
	if got := c.filterScenes(all, "vpn=不可拨"); len(got) != 1 || got[0].id != "a" {
		t.Fatal(got)
	}
	c.scenes[1].subscriptionDefault = true
	if got := c.filterScenes(all, "默认=订阅"); len(got) != 1 || got[0].ordinal != 2 || c.sceneAllowed("edit", got[0].id) {
		t.Fatal(got)
	}
}

func TestSceneBrowserLineNumbers(t *testing.T) {
	c := catalog{lines: []lineRow{{id: "disabled", kind: "vpn"}, {id: "d", kind: "direct", name: "Same", enabled: true}, {id: "v", kind: "vpn", name: "Same", enabled: true, server: "hidden.invalid"}}, scenes: []sceneRow{{id: "a", defaultID: "d", vpnID: "v", bindings: 1}, {id: "b", defaultID: "v", vpnID: "v"}, {id: "c", subscriptionDefault: true, defaultID: "d"}, {id: "other", defaultID: "missing", vpnID: "missing"}}}
	rows := c.sceneChoices()
	if !strings.Contains(rows[0].label, "默认 F3 #2") || !strings.Contains(rows[0].label, "单目标 VPN F3 #3") || strings.Contains(fmt.Sprint(rows), "hidden.invalid") {
		t.Fatal(rows)
	}
	if strings.Count(rows[1].label, "Same") != 1 || strings.Count(rows[1].label, "F3 #3") != 2 {
		t.Fatal(rows[1])
	}
	if strings.Contains(rows[2].label, "F3") || !strings.Contains(rows[2].label, "订阅出口（只读）") || !strings.Contains(rows[2].label, "单目标 无") {
		t.Fatal(rows[2])
	}
	if strings.Count(rows[3].label, "线路未找到") != 2 || strings.Contains(rows[3].label, "missing") {
		t.Fatal(rows[3])
	}
	if got := c.filterScenes(rows, "默认=#2 VPN=#3"); len(got) != 1 || got[0].id != "a" {
		t.Fatal(got)
	}
	c.lines[2].insecure = true
	if !strings.Contains(c.sceneChoices()[0].label, "F3 #3 · Same（不可拨）") {
		t.Fatal(c.sceneChoices())
	}
}
