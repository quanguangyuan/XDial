package main

import "testing"

type fakeProber struct{ t *testing.T }

func (p fakeProber) ProbeOutboundIPForFamily(tag, family string, ms int) (string, error) {
	if tag != "vpn" || family != "ipv4" || ms != 6000 {
		p.t.Errorf("unexpected address query %s %s %d", tag, family, ms)
	}
	return "203.0.113.42", nil
}
func (p fakeProber) TestOutbound(tag, target string, ms int) (int, error) {
	if tag != "vpn" || target != "https://latency.invalid" || ms != 5000 {
		p.t.Errorf("unexpected latency query %s %s %d", tag, target, ms)
	}
	return 45, nil
}
func probeFixture() *connectionLines {
	return &connectionLines{shown: []shownLine{{id: "group"}, {id: "work", tag: "vpn"}}, urls: map[string]string{"work": "https://latency.invalid"}}
}
func TestReviewedProbeInputs(t *testing.T) {
	c := probeFixture()
	for _, q := range []probeRequest{{0, probeAddress}, {1, 5}, {^uint32(0), probeLatency}} {
		if got := c.query(fakeProber{t}, q); got != (probeReply{}) {
			t.Fatal(q, got)
		}
	}
	if got := c.query(fakeProber{t}, probeRequest{1, probeLatency}); got != (probeReply{ms: 45}) {
		t.Fatal(got)
	}
	if got := c.query(fakeProber{t}, probeRequest{1, probeAddress}); got != (probeReply{ipv4: [4]byte{203, 0, 113, 42}}) {
		t.Fatal(got)
	}
}
func TestConnectionLinesRemainOnReviewedOutlet(t *testing.T) {
	p := proxyFixture()
	p.Scenarios[0].DefaultLineID = "ss"
	lib, c := proxyLibrary(t, p, "proxy")
	raw, err := packetProfile(lib, c.proxySelection())
	if err != nil {
		t.Fatal(err)
	}
	active, err := reviewedLines(raw)
	if err != nil {
		t.Fatal(err)
	}
	p.Scenarios[0].DefaultLineID = "tj"
	p.Lines[2].Name = "renamed"
	p.Scenarios[0].Bindings[0].LineID = "tj"
	next, changed := proxyLibrary(t, p, "proxy")
	updated, err := packetProfile(next, changed.proxySelection())
	if err != nil {
		t.Fatal(err)
	}
	after, err := reviewedLines(updated)
	if err != nil {
		t.Fatal(err)
	}
	if active.shown[0].id != "ss" || active.inUse[0] != "ss" || active.lines["ss"].Name != "ss" || active.shown[1].id != "direct" || after.shown[0].id != "tj" || after.inUse[0] != "tj" {
		t.Fatal(active.shown, after.shown)
	}
}
