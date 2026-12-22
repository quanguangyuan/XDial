package main

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestConnectionDetails(t *testing.T) {
	c := catalog{active: "s", automatic: true}
	c.scenes = []sceneRow{{id: "s", name: "酒店", defaultID: "vpn", autoIcon: "hotel"}}
	c.lines = []lineRow{{id: "vpn", name: "总部"}, {id: "direct", name: "Direct"}}
	c.rules = []ruleRow{{id: "cn", name: "国内", enabled: true}, {id: "old", name: "旧规则"}}
	c.mappings = map[string]mappingRow{"s": {bindings: []bindingRow{{rule: "cn", line: "direct"}, {rule: "old", line: "vpn"}}}}
	f := c.connectionFacts(systemSelection{scene: "s", line: "vpn", server: "vpn.example.test"}, 0)
	since := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	text := f.details(liveFacts{since: since, now: since.Add(3723 * time.Second), addresses: []string{"10.0.0.2"}, dns: []string{"10.0.0.53"}, reach: "场景分流已启用"})
	for _, want := range []string{"🏨 酒店（自动选择）", "总部 · vpn.example.test", "默认出口　总部", "01:02:03", "10.0.0.2", "10.0.0.53", "场景分流已启用", "1. 国内 → 直连", "2. 旧规则（已停用） → 总部", "其余流量 → 总部", "流量统计 · 暂无有效采样"} {
		if !strings.Contains(text, want) {
			t.Fatalf("details miss %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "SOCKS5") {
		t.Fatal("SOCKS5 row shown without sharing")
	}
	f.socksPort = 5181
	for _, l := range []struct {
		live liveFacts
		want string
	}{
		{liveFacts{socksConfigured: true, socksListening: true}, "正在监听 127.0.0.1:5181"},
		{liveFacts{socksConfigured: true}, "未在监听"},
		{liveFacts{}, "暂时无法确认"},
	} {
		if !strings.Contains(f.details(l.live), l.want) {
			t.Fatalf("SOCKS5 state %q missing", l.want)
		}
	}
	empty := catalog{}.connectionFacts(systemSelection{}, 0).details(liveFacts{})
	if !strings.Contains(empty, "无规则映射") || !strings.Contains(empty, "本机地址　未读到") {
		t.Fatal("empty facts must still read clearly")
	}
	var many []bindingRow
	for i := 0; i < maxDetailMappings+3; i++ {
		many = append(many, bindingRow{rule: fmt.Sprint(i), line: "direct"})
	}
	c.mappings["s"] = mappingRow{bindings: many}
	if !strings.Contains(c.connectionFacts(systemSelection{scene: "s"}, 0).details(liveFacts{}), "另有 3 条未列出") {
		t.Fatal("long mapping lists must be cut")
	}
}

// The overview under the traffic pill follows the Mac: it only expands with
// something to show, the ↻ and 分流规则 rows react in their own rows, and
// the alert band pushes everything below the dial header down.
func TestConnectedOverviewHits(t *testing.T) {
	c := catalog{}
	p := homePanel{}
	f := p.footer(c)
	if hit, _ := p.footerHit(c, 180, f+20); hit != "" || p.detailsHeight() != 0 {
		t.Fatal("nothing to expand without lines or rules")
	}
	p.lines = []liveLine{{id: "direct", name: "直连", retest: true}, {id: "vpn", name: "VPN"}}
	p.routes = []liveRoute{{rule: "Intranet", line: "VPN"}}
	if hit, _ := p.footerHit(c, 180, f+20); hit != "details" {
		t.Fatal("pill toggles the overview")
	}
	p.details = true
	top := p.linesTop(c)
	if hit, i := p.footerHit(c, 320, top+lineRowHeight/2); hit != "retest" || i != 0 {
		t.Fatalf("retest row 0: %s %d", hit, i)
	}
	if hit, _ := p.footerHit(c, 320, top+lineRowHeight+5); hit != "" {
		t.Fatal("a row without a test target has no ↻")
	}
	if hit, _ := p.footerHit(c, 60, p.rulesTop(c)+5); hit != "rules" {
		t.Fatal("分流规则 header toggles")
	}
	closed := p.height(c)
	p.rules = true
	if p.height(c) != closed+routeRowHeight+4 {
		t.Fatal("expanded rules add their rows")
	}
	before := p.accountY(c)
	p.health = lineHealth{names: []string{"直连"}}
	if p.accountY(c) != before+bandHeight+8 || !p.bandButton(300, bandTop+20) || p.bandButton(100, bandTop+20) {
		t.Fatal("band geometry")
	}
}

func TestLineHealthTints(t *testing.T) {
	if (lineHealth{}).heroTint() != heroSuccess {
		t.Fatal("healthy dial is the success tint")
	}
	some := lineHealth{names: []string{"a"}}
	if some.heroTint() != heroWarning || some.summary() != "部分线路测速连续失败" || some.bandTint() != panelWarning {
		t.Fatal("some failing is the warning tint")
	}
	all := lineHealth{names: []string{"a"}, all: true}
	if all.heroTint() != heroDanger || all.summary() != "所有使用中的线路测速连续失败" || all.bandTint() != panelDanger {
		t.Fatal("all failing is the danger tint")
	}
}

func TestListenerOwnedBy(t *testing.T) {
	row := func(state uint32, a, b, c, d byte, port uint16, pid uint32) []byte {
		r := make([]byte, 24)
		binary.LittleEndian.PutUint32(r, state)
		r[4], r[5], r[6], r[7] = a, b, c, d
		binary.BigEndian.PutUint16(r[8:], port)
		binary.LittleEndian.PutUint32(r[20:], pid)
		return r
	}
	table := func(rows ...[]byte) []byte {
		out := binary.LittleEndian.AppendUint32(nil, uint32(len(rows)))
		for _, r := range rows {
			out = append(out, r...)
		}
		return out
	}
	t1 := table(row(2, 0, 0, 0, 0, 5181, 7), row(2, 127, 0, 0, 1, 5181, 9))
	if owned, ok := listenerOwnedBy(t1, 5181, 9); !owned || !ok {
		t.Fatal("worker listener not found")
	}
	if owned, ok := listenerOwnedBy(t1, 5181, 7); owned || !ok {
		t.Fatal("a wildcard listener of another process must not count")
	}
	if owned, _ := listenerOwnedBy(table(row(5, 127, 0, 0, 1, 5181, 9)), 5181, 9); owned {
		t.Fatal("only LISTEN rows count")
	}
	if _, ok := listenerOwnedBy(t1[:30], 5181, 9); ok {
		t.Fatal("truncated table accepted")
	}
}
