package main

import (
	"github.com/kafeifei/xdial/core/config"
	"net/netip"
	"sslcon/session"
	"strings"
	"testing"
	"time"
)

func TestHomeInternet(t *testing.T) {
	p := scopedFixture()
	sc := p.ActiveScenario()
	sel := systemSelection{scene: sc.ID, line: sc.DefaultLineID, server: "gateway.example.test"}
	p.RuleSets[0].CIDRs = []string{"8.8.4.0/24"}
	body, e := internetPayload(p, sel)
	if e != nil {
		t.Fatal(e)
	}
	slot := accountSlot("employee", sel)
	if _, e = encodeGateway(body); e == nil {
		t.Fatal("unexpected anonymous public mode")
	}
	raw := "@" + slot + "\n" + body
	rec, e := encodeGateway(raw)
	if e != nil {
		t.Fatal(e)
	}
	got, e := rec.decode()
	if e != nil || raw != got {
		t.Fatal("transport")
	}
	_, exclude, public, e := dialGateway(slot, body)
	if e != nil || !public {
		t.Fatal(e)
	}
	for _, bad := range []string{"127.0.0.0/8", "::/0", "0.0.0.0/0", "8.8.4.0/24", "8.8.5.1/24"} {
		if _, _, _, e := dialGateway(slot, body+"\n"+bad); e == nil {
			t.Fatal(bad)
		}
	}
	s := &session.ConnSession{VPNAddress: "10.1.0.7", MTU: 1400, DNS: []string{"10.0.0.1"}, SplitExclude: []string{"1.0.0.0/24"}}
	gateway := netip.MustParseAddr("9.9.9.9")
	existing := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("4.2.2.0/24")}
	for _, includes := range [][]string{nil, {"0.0.0.0/0"}, {"10.0.0.0/8"}, {"10.0.0.0/8", "8.8.8.0/24"}} {
		s.SplitInclude = includes
		plan, e := planDial(s, gateway, existing, exclude, true)
		if e != nil {
			t.Fatal(e)
		}
		for _, r := range plan.routes {
			if r.Bits() == 0 {
				t.Fatal("changed default route")
			}
		}
		for _, a := range []string{"127.0.0.1", "224.0.0.1", "169.254.1.2", "100.64.0.1", "9.9.9.9", "8.8.4.4", "10.1.0.7", "4.2.2.2", "1.0.0.1"} {
			if plan.allowed.Contains(netip.MustParseAddr(a)) {
				t.Fatal(a)
			}
		}
		if !plan.allowed.Contains(netip.MustParseAddr("10.0.0.1")) {
			t.Fatal("lost internal DNS")
		}
		pub := netip.MustParseAddr("8.8.8.8")
		want := len(includes) != 1 || includes[0] != "10.0.0.0/8"
		packet := make([]byte, 20)
		packet[0] = 0x45
		packet[3] = 20
		copy(packet[12:], plan.local.AsSlice())
		copy(packet[16:], pub.AsSlice())
		if plan.accepts(packet, false) != want {
			t.Fatal("outbound", includes)
		}
		copy(packet[16:], plan.local.AsSlice())
		copy(packet[12:], pub.AsSlice())
		if plan.accepts(packet, true) != want {
			t.Fatal("inbound", includes)
		}
	}
	sc.DefaultLineID = "direct"
	if _, e = internetPayload(p, sel); e == nil {
		t.Fatal("direct default widened")
	}
}
func TestHomePanel(t *testing.T) {
	c := catalog{scenes: []sceneRow{{id: "s", name: "Office", defaultID: "direct"}, {}, {}, {}}, active: "s"}
	for _, p := range []homePanel{{}, {expanded: true}, {details: true, internet: true}} {
		h := p.height(c)
		s := surface{w: 360, h: h, scale: 1, pix: make([]uint32, 360*h)}
		labels := s.homeView(p, c, trayView{phase: trayOnline}, "已连接", "00:02:11", "", "账号", "已保存", trafficMeter{}, time.Now())
		for _, l := range labels {
			if l.y+l.h > h || l.x+l.w > 360 || strings.Contains(l.label, "F2 #") {
				t.Fatalf("%+v", l)
			}
		}
	}
}
func checkEmployeeDial(t *testing.T, lib string, c catalog) {
	raw, e := config.ProfileLibraryRuntime(lib)
	if e != nil {
		t.Fatal("runtime")
	}
	p, e := config.ParseProfile([]byte(raw))
	if e != nil {
		t.Fatal("profile")
	}
	sel := c.systemSelection(false)
	if sel.line != p.ActiveScenario().DefaultLineID {
		return
	}
	body, e := internetPayload(p, sel)
	if e != nil {
		t.Fatal("default VPN cannot request public ranges", e)
	}
	if _, e = encodeGateway("@" + accountSlot("employee", sel) + "\n" + body); e != nil {
		t.Fatal("employee request encoding")
	}
	t.Log("employee default VPN public IPv4 request validated")
}
