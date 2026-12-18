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

func TestSceneBrowserPagedManagement(t *testing.T) {
	// Leave two other scenes ahead of the same-name rows. The visible page
	// index and the full scene ordinal must never be interchangeable.
	var rows, sources strings.Builder
	for i := 3; i <= 30; i++ {
		fmt.Fprintf(&rows, ",{\"id\":\"s%d\",\"name\":\"同名\",\"default_line_id\":\"direct\"}", i)
		fmt.Fprintf(&sources, ",\"s%d\":\"local\"", i)
	}
	lib := strings.Replace(editFixture, "}],\n \"activeScenarioID\":\"a\"", "}"+rows.String()+"],\n \"activeScenarioID\":\"s28\"", 1)
	lib = strings.Replace(lib, "\"b\":\"local\"", "\"b\":\"local\""+sources.String(), 1)
	c, err := projectLibrary(lib)
	if err != nil || len(c.scenes) != 30 || c.active != "s28" {
		t.Fatal("fixture", err)
	}
	c.mappings["s29"] = mappingRow{remote: true}
	for _, tc := range []struct {
		mode, row int
		want      string
	}{{4, 11, "edit"}, {5, 11, "remove"}, {6, 11, "copy"}, {7, 11, "move"}, {5, 9, ""}, {5, 10, ""}, {4, 10, ""}} {
		step := 0
		got := browseScenes(c, func() bool { return true }, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				return 1
			case 2:
				if !items[8].disabled || items[10].disabled || !strings.Contains(items[10].title, "#28") || !strings.HasPrefix(items[12].title, "3.") {
					t.Fatal(items)
				}
				return 10
			case 3:
				if !items[9].disabled || !items[10].disabled || !items[13].checked || !strings.HasPrefix(items[12].title, "27.") {
					t.Fatal(items)
				}
				return tc.mode
			case 4:
				if !items[9].checked || !items[10].disabled || !strings.HasPrefix(items[11].title, "30.") {
					t.Fatal(items)
				}
				return tc.row
			}
			t.Fatal("unexpected menu")
			return -1
		}, func(string) string { return "同名" })
		if got.op != tc.want || got.op != "" && got.scene.id != "s30" || !c.automatic || c.active != "s28" {
			t.Fatal(tc, got)
		}
		switch got.op {
		case "edit":
			next := editTestApply(t, lib, catalogEdit{op: "scene", id: got.scene.id, name: "Edited", lineID: "direct"})
			updated, err := projectLibrary(next)
			if err != nil || updated.scene("s30").name != "Edited" || updated.scene("s28").name != "同名" || updated.active != "s28" || !updated.automatic {
				t.Fatal("wrong edit", err)
			}
		case "remove":
			text, ok := c.sceneRemovalSummary(got.scene.id)
			if !ok || !strings.Contains(text, "第 30 项") {
				t.Fatal(text)
			}
			next := editTestApply(t, lib, catalogEdit{op: "removeScene", id: got.scene.id})
			updated, err := projectLibrary(next)
			if err != nil || updated.scene("s30").id != "" || len(updated.scenes) != 29 || updated.active != "s28" || !updated.automatic {
				t.Fatal("wrong removal", err)
			}
		}
	}
}

func TestSceneBrowserPageSearchAndExpiry(t *testing.T) {
	c := catalog{active: "1"}
	for i := 1; i <= 26; i++ {
		c.scenes = append(c.scenes, sceneRow{id: fmt.Sprint(i), name: "same"})
	}
	step := 0
	got := browseScenes(c, func() bool { return true }, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 1
		case 2:
			if !items[10].disabled || !strings.Contains(items[10].title, "不在结果") {
				t.Fatal(items)
			}
			return 9
		case 3:
			return 4
		case 4:
			return 3
		case 5:
			return 1
		case 6:
			if !strings.HasPrefix(items[12].title, "14.") || !strings.HasPrefix(items[13].title, "15.") {
				t.Fatal(items)
			}
			return 8
		case 7:
			if !strings.HasPrefix(items[12].title, "2.") {
				t.Fatal(items)
			}
			return 2
		case 8:
			if !items[12].checked || !items[2].disabled {
				t.Fatal(items)
			}
			return 9
		case 9:
			return 12
		}
		t.Fatal("unexpected menu")
		return -1
	}, func(string) string { return "#2,3,4,5,6,7,8,9,10,11,12,13,14,15" })
	if got.op != "select" || got.scene.id != "13" {
		t.Fatal(got)
	}
	live := true
	got = browseScenes(c, func() bool { return live }, func([]menuItem) int { live = false; return 9 }, nil)
	if got.op != "" {
		t.Fatal("stale page accepted")
	}
}
