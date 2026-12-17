package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestRegionEvidence(t *testing.T) {
	for _, tc := range []struct {
		body  string
		trace bool
		want  string
	}{{" cn\n", false, "CN"}, {"loc=hk\n", true, "HK"}, {"loc=XX", true, ""}, {"<html>", false, ""}, {"loc=T1", true, ""}, {"loc=MO\nloc=CN", true, ""}} {
		if regionCode(tc.body, tc.trace) != tc.want {
			t.Fatal(tc)
		}
	}
	var calls atomic.Int32
	code := lookupRegion(context.Background(), time.Hour, func(_ context.Context, url string) string {
		calls.Add(1)
		if url == appleGCC {
			return "CN"
		}
		return ""
	})
	if code != "CN" || calls.Load() != 1 {
		t.Fatal("unexpected fallback")
	}
	code = lookupRegion(context.Background(), time.Millisecond, func(ctx context.Context, url string) string {
		if url == appleGCC {
			<-ctx.Done()
			return ""
		}
		return "HK"
	})
	if code != "HK" {
		t.Fatal("stagger")
	}
	code = lookupRegion(context.Background(), time.Hour, func(_ context.Context, url string) string {
		if url == appleGCC {
			return ""
		}
		return "MO"
	})
	if code != "MO" {
		t.Fatal("early fallback")
	}
}
func TestRegionConsent(t *testing.T) {
	lib := autoFixture(t)
	lib = editTestApply(t, lib, catalogEdit{op: "automatic", enabled: true, autoConsent: true})
	c, e := projectLibrary(lib)
	if e != nil || !c.autoConsent || !c.hasRegions {
		t.Fatal("consent missing")
	}
	lib = editTestApply(t, lib, catalogEdit{op: "automatic", enabled: true, id: "office"})
	c, _ = projectLibrary(lib)
	if !c.autoConsent {
		t.Fatal("lost consent")
	}
	lib = editTestApply(t, lib, catalogEdit{op: "select", id: "office"})
	c, _ = projectLibrary(lib)
	if c.autoConsent || c.automatic {
		t.Fatal("manual override")
	}
}
