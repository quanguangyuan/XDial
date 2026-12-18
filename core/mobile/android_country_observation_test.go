package mobile

import "testing"

func TestAndroidCountryBudget(t *testing.T) {
	for _, tc := range []struct{ first, second, want string }{
		{"", "", ""}, {"", "HK", "HK"}, {"CN", "", "CN"}, {"JP", "MO", "MO"},
	} {
		var c AndroidCountryObservation
		c.Select(1, "wlan0:gw", "home", 1)
		if !c.NeedsProbe() {
			t.Fatal("missing preflight")
		}
		c.Record(tc.first)
		if c.NeedsProbe() != (tc.first == "") {
			t.Fatalf("unexpected immediate retry: %+v", tc)
		}
		if tc.first != "" {
			c.Ready()
		}
		if !c.NeedsProbe() {
			t.Fatal("missing second attempt")
		}
		c.Record(tc.second)
		for i := 0; i < 100; i++ {
			c.Select(1, "wlan0:gw", "home", 1)
			c.Ready()
			c.Record("US")
			if c.NeedsProbe() || c.Country() != tc.want {
				t.Fatalf("budget or result changed: %+v, got %+v", tc, c)
			}
		}
	}
}

func TestAndroidCountryReset(t *testing.T) {
	var c AndroidCountryObservation
	for _, key := range []struct {
		handle, mode int64
		path, ssid   string
	}{
		{1, 1, "a", "home"}, {1, 2, "a", "home"}, {1, 2, "a", "work"}, {2, 2, "a", "work"}, {2, 2, "b", "work"},
	} {
		c.Select(key.handle, key.path, key.ssid, key.mode)
		if c.Country() != "" || !c.NeedsProbe() {
			t.Fatalf("stale observation for %+v", key)
		}
		c.Record("CN")
	}
	c.Clear()
	if c.Country() != "" || !c.NeedsProbe() {
		t.Fatal("session retained observation")
	}
}
