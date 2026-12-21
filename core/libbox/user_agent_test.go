package libbox

import (
	"testing"

	"github.com/kafeifei/xdial/core/engine"
)

func TestSetClientVersionForwardsToEngine(t *testing.T) {
	old := engine.ClientVersion()
	t.Cleanup(func() {
		engine.SetClientVersion(old)
	})

	SetClientVersion("0.9.15")
	if got := engine.ClientVersion(); got != "0.9.15" {
		t.Fatalf("engine.ClientVersion() = %q, want %q", got, "0.9.15")
	}

	SetClientVersion("")
	if got := engine.ClientVersion(); got != "" {
		t.Fatalf("engine.ClientVersion() = %q, want empty", got)
	}
}

func TestSetClientIdentityNormalizesHostDeviceType(t *testing.T) {
	old := engine.CurrentClientIdentity()
	t.Cleanup(func() {
		engine.SetClientIdentity(old.AppVersion, old.Platform, old.PlatformVersion, old.DeviceType)
	})
	for _, tc := range []struct{ platform, raw, want string }{
		{"macOS", "Mac", "desktop"},
		{"tvOS", "tv", "tv"},
		{"iPadOS", "Tablet", "tablet"},
		{"Android", "phone", "phone"},
		{"OpenHarmony", "2in1", "desktop"},
		{"OpenHarmony", "wearable", "watch"},
		{"OpenHarmony", "unrecognized model", "unknown"},
	} {
		SetClientIdentity("1.2.3", tc.platform, "5.0", tc.raw)
		got := engine.CurrentClientIdentity()
		if string(got.DeviceType) != tc.want || got.Platform != tc.platform || got.PlatformVersion != "5.0" || got.AppVersion != "1.2.3" {
			t.Errorf("identity for %s/%q = %+v, want device type %q", tc.platform, tc.raw, got, tc.want)
		}
	}
}
