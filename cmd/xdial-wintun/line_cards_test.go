package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/config"
)

func cardLabels(fields []lineCardField) []string {
	var out []string
	for _, f := range fields {
		out = append(out, f.label)
	}
	return out
}

// New cards use the Mac default names and ports and list fields in Mac order.
func TestLineCardFieldsFollowMac(t *testing.T) {
	want := map[config.LineType][]string{
		config.LineTypeVPN:         {"名称", "服务器", "账号", "跳过证书验证"},
		config.LineTypeTrojan:      {"名称", "服务器", "端口", "SNI", "密码", "跳过证书验证"},
		config.LineTypeShadowsocks: {"名称", "服务器", "端口", "加密方法", "密码"},
		config.LineTypeVMess:       {"名称", "服务器", "端口", "UUID", "Alter ID"},
		config.LineTypeAnyTLS:      {"名称", "服务器", "端口", "SNI", "密码", "跳过证书验证"},
		config.LineTypeTailscale:   {"名称", "出口节点", "MagicDNS"},
	}
	names := map[config.LineType]string{config.LineTypeVPN: "AnyConnect", config.LineTypeTrojan: "Trojan 节点", config.LineTypeShadowsocks: "SS 节点", config.LineTypeVMess: "VMess 节点", config.LineTypeAnyTLS: "AnyTLS 节点", config.LineTypeTailscale: "Tailscale"}
	ports := map[config.LineType]string{config.LineTypeTrojan: "443", config.LineTypeShadowsocks: "8388", config.LineTypeVMess: "443", config.LineTypeAnyTLS: "443"}
	for _, k := range lineKinds {
		l := lineDraft(k)
		if l.Name != names[k] || !l.Enabled {
			t.Fatal("draft", k, l.Name)
		}
		fields := lineCardFields(l, false)
		if got := cardLabels(fields); !slices.Equal(got, want[k]) {
			t.Fatalf("%s: %q", k, got)
		}
		for _, f := range fields {
			if f.label == "端口" && f.value != ports[k] {
				t.Fatal("port", k, f.value)
			}
			if f.kind == cardInsecure && (!f.readOnly || f.selected != 0 || !strings.Contains(f.note, "Windows 版暂不支持")) {
				t.Fatal("insecure must stay off and read-only", k)
			}
			if f.kind == cardSecret && f.cue != "" {
				t.Fatal("new line secret cue", k)
			}
		}
	}
	saved := lineCardFields(config.Line{Type: config.LineTypeTrojan, Name: "T", TrojanServer: "proxy.invalid", TrojanPort: 8443, TrojanPassword: "synthetic-test-only"}, true)
	for _, f := range saved {
		if strings.Contains(f.value, "synthetic-test-only") {
			t.Fatal("a secret reached a card field")
		}
		if f.kind == cardSecret && (f.value != "" || f.cue != keepSecretCue) {
			t.Fatal("saved secret must start empty", f)
		}
	}
}

func TestLineCardEditUsesModel(t *testing.T) {
	lib, err := initialLibrary("")
	if err != nil {
		t.Fatal(err)
	}
	fields := lineCardFields(lineDraft(config.LineTypeTrojan), false)
	if _, err := cardEdit(config.LineTypeTrojan, "", true, fields); err != nil {
		t.Fatal(err)
	}
	e, _ := cardEdit(config.LineTypeTrojan, "", true, fields)
	if _, err := editLibrary(lib, e); err == nil {
		t.Fatal("an incomplete draft was saved")
	}
	for i := range fields {
		switch fields[i].label {
		case "服务器":
			fields[i].value = "proxy.invalid"
		case "密码":
			fields[i].value = "synthetic-test-only"
		}
	}
	e, _ = cardEdit(config.LineTypeTrojan, "", true, fields)
	if e.op != "endpoint" || e.fields[0].Value != "Trojan 节点" || e.fields[2].Value != "443" {
		t.Fatal("mapping", e.op)
	}
	if lib, err = editLibrary(lib, e); err != nil {
		t.Fatal(err)
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(c.lines, func(l lineRow) bool { return l.name == "Trojan 节点" }); i < 0 {
		t.Fatal("draft not saved")
	}
	vpn, _ := cardEdit(config.LineTypeVPN, "x", false, []lineCardField{{slot: 0, value: "A"}, {slot: 1, value: " vpn.invalid "}, {slot: -1, kind: cardAccount}})
	if vpn.op != "vpn" || vpn.name != "A" || vpn.server != "vpn.invalid" || vpn.id != "x" {
		t.Fatal("vpn mapping", vpn)
	}
	if !cardChanged(fields, append([]lineCardField(nil), fields...)) {
		t.Fatal("a typed secret always counts as a change")
	}
}

func TestCopyAndRemoveLine(t *testing.T) {
	lib, err := initialLibrary("")
	if err != nil {
		t.Fatal(err)
	}
	add := func(name string) string {
		f := endpointFields(config.LineTypeTrojan, config.Line{})
		f[0].Value, f[1].Value, f[3].Value = name, "proxy.invalid", "synthetic-test-only"
		before, _ := projectLibrary(lib)
		ids := lineIDs(before)
		if lib, err = editLibrary(lib, catalogEdit{op: "endpoint", protocol: config.LineTypeTrojan, fields: f}); err != nil {
			t.Fatal(err)
		}
		after, _ := projectLibrary(lib)
		return newLineID(ids, after)
	}
	a := add("A")
	b := add("B")
	for range 2 {
		if lib, err = editLibrary(lib, catalogEdit{op: "copyLine", id: a}); err != nil {
			t.Fatal(err)
		}
	}
	c, _ := projectLibrary(lib)
	var order []string
	for _, l := range c.lines {
		if strings.HasPrefix(l.name, "A") || l.name == "B" {
			order = append(order, l.name)
		}
	}
	// Each copy lands right after the original, de-duplicated like the Mac.
	if !slices.Equal(order, []string{"A", "A 副本 2", "A 副本", "B"}) {
		t.Fatalf("order %q", order)
	}
	raw, _ := config.ProfileLibraryRuntime(lib)
	p, _ := config.ParseRuntimeProfile([]byte(raw))
	for _, l := range p.Lines {
		if strings.HasPrefix(l.Name, "A 副本") && (l.TrojanPassword != "synthetic-test-only" || l.ID == a) {
			t.Fatal("copy must keep the protocol secret under a new ID")
		}
	}
	// Referenced lines and AnyConnect lines are not removed this way.
	lib = editTestApply(t, lib, catalogEdit{op: "scene", name: "Uses B", lineID: b})
	if _, err := editLibrary(lib, catalogEdit{op: "removeEndpoint", id: b}); !errors.Is(err, errLineReferenced) {
		t.Fatal("referenced", err)
	}
	if _, err := editLibrary(lib, catalogEdit{op: "removeEndpoint", id: "direct"}); err == nil {
		t.Fatal("direct removed")
	}
	if lib, err = editLibrary(lib, catalogEdit{op: "removeEndpoint", id: a}); err != nil {
		t.Fatal(err)
	}
	c, _ = projectLibrary(lib)
	if slices.ContainsFunc(c.lines, func(l lineRow) bool { return l.id == a }) {
		t.Fatal("not removed")
	}
	if copyLineName("X", []string{"X 副本", "X 副本 2"}) != "X 副本 3" {
		t.Fatal("copy naming")
	}
}

func TestLineItemsLayout(t *testing.T) {
	got := lineItems(2, 1, 1, 3)
	want := []lineItem{{0, -1, -1}, {1, -1, -1}, {1, -1, 0}, {1, -1, 1}, {1, -1, 2}, {1, -1, 3}, {-1, 0, -1}}
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	if got := lineItems(1, 2, -3, 0); !slices.Equal(got, []lineItem{{0, -1, -1}, {-1, 0, -1}, {-1, 1, -1}, {-1, 1, 0}}) {
		t.Fatalf("draft %v", got)
	}
	if lineItemHeight(lineItem{0, -1, -1}, nil) != 54 || lineItemHeight(lineItem{0, -1, 2}, nil) != 34 {
		t.Fatal("heights")
	}
	if msg, bad := lineCardFooter(config.LineTypeTrojan, true, "", "x"); msg != "x" || !bad {
		t.Fatal("error first")
	}
	if !latencyBad("失败") || !latencyBad("超时") || latencyBad("417 ms") || latencyBad("测速中…") {
		t.Fatal("only failures use the danger color")
	}
	l := layoutLineHeader(600, 1)
	if st := l.withStatus(1); !(st.status[0] == l.name[0] && st.status[1] == st.name[0] && st.name[0] < st.name[1]) {
		t.Fatalf("status column %+v", st)
	}
	if !(l.chevron[1] <= l.name[0] && l.name[1] <= l.info[0] && l.info[1] <= l.latency[0] && l.latency[1] <= l.retest[0] && l.retest[1] <= l.protocol[0] && l.protocol[1] <= l.source[0] && l.source[1] <= l.toggle[0] && l.toggle[1] <= l.copy[0] && l.copy[1] <= l.trash[0] && l.trash[1] <= 600) {
		t.Fatalf("header columns overlap %+v", l)
	}
}
