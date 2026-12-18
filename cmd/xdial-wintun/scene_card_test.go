package main

import (
	"strings"
	"testing"
)

func TestSceneCardProjection(t *testing.T) {
	lib := strings.Replace(routeFixture(t), "\"lines\":[", "\"lines\":[{\"id\":\"other-vpn\",\"name\":\"Free\",\"enabled\":true,\"type\":\"vpn\",\"vpn_server\":\"hidden.invalid\"},", 1)
	lib = editTestApply(t, lib, catalogEdit{op: "defaultOutlet", id: "a", previousLineID: "direct", lineID: "free"})
	check := func(id string, mapping int) {
		t.Helper()
		c, err := projectLibrary(lib)
		if err != nil {
			t.Fatal(err)
		}
		sc := c.sceneCard(c.active)
		numbers := c.lineNumbers()
		if c.selected().id != id || sc.outlet != "F3 "+numbers["free"]+" · Free" || sc.vpn != "F3 "+numbers[id]+" · Free" || sc.problem != "" {
			t.Fatal(sc)
		}
		if mapping == 0 && sc.origin != "默认出口" || mapping == 1 && !strings.HasPrefix(sc.origin, "F6 第 1 条映射 · F8 #") {
			t.Fatal(sc)
		}
		rows := c.cards("Wi-Fi 已匹配")
		if len(rows) != 5 || rows[4].label != "Wi-Fi 已匹配" || !strings.Contains(rows[1].label, sc.outlet) || rows[2].label != sc.vpn || !strings.Contains(rows[3].label, sc.origin) {
			t.Fatal(rows)
		}
		if rows[0].y+rows[0].h > rows[1].y || rows[1].y+rows[1].h > rows[4].y || rows[4].y+rows[4].h > 303 {
			t.Fatal("automatic status overwrote scene")
		}
		details := c.description()
		if !strings.Contains(details, sc.details()) || strings.Contains(details, "已连接") || strings.Contains(details, ".invalid") || strings.Contains(details, "SENSITIVE") {
			t.Fatal(details)
		}
	}
	check("free", 0)
	lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", ruleID: "one", lineID: "other-vpn"})
	check("other-vpn", 1)
	lib = editTestApply(t, lib, catalogEdit{op: "setBinding", id: "a", ruleID: "one", lineID: "free"})
	lib = editTestApply(t, lib, catalogEdit{op: "addBinding", id: "a", ruleID: "two", lineID: "free"})
	check("free", 1)
}

func TestSceneCardOrdinalsAndFailures(t *testing.T) {
	c := catalog{active: "b",
		scenes: []sceneRow{{id: "a", name: "同名"}, {id: "b", name: "同名", defaultID: "d", vpnID: "v", bindings: 2}},
		lines:  []lineRow{{id: "off"}, {id: "d", name: "同名", enabled: true}, {id: "v", name: "同名", kind: "vpn", enabled: true, server: "hidden.invalid"}},
	}
	c.mappings = map[string]mappingRow{"b": {bindings: []bindingRow{{line: "d"}, {line: "v"}}}}
	rows := c.cards("ignored")
	if len(rows) != 4 || rows[0].label != "F2 #2 · 同名" || rows[1].label != "2 条绑定 · 默认 F3 #2 · 同名" || rows[2].label != "F3 #3 · 同名" || !strings.HasSuffix(rows[3].label, "F6 第 2 条映射") {
		t.Fatal(rows)
	}
	c.lines[2].insecure = true
	if !strings.Contains(c.description(), "证书不安全") || !strings.HasPrefix(c.cards("")[3].label, "证书不安全") {
		t.Fatal(c.description())
	}
	c.scenes[1].subscriptionDefault = true
	c.scenes[1].vpnID = ""
	if got := c.description(); !strings.Contains(got, "订阅出口（只读）") || strings.Contains(got, "F3") || strings.Contains(got, "选择依据") || c.cards("")[2].label != "管理线路" {
		t.Fatal(got)
	}
	c.scenes[1].subscriptionDefault = false
	c.scenes[1].vpnID = "missing"
	c.scenes[1].defaultID = "missing"
	if got := c.description(); strings.Contains(got, "missing") || strings.Count(got, "线路未找到") != 2 {
		t.Fatal(got)
	}
	c.active = ""
	if c.cards("")[0].label != "选择场景" {
		t.Fatal("missing scene")
	}
}
