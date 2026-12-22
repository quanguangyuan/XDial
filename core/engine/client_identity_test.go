package engine

import (
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"sslcon/base"
	"sslcon/utils"
)

// http.ReadRequest and Header.Get normalize names, hiding casing bugs on
// gateways such as ocserv 1.3.0. Check the actual HTTP/1 header bytes.
func checkWireIdentity(t *testing.T, h http.Header, platform, device string) {
	t.Helper()
	var wire strings.Builder
	if err := h.Write(&wire); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"Platform": platform, "DeviceType": device, "PlatformVersion": ""} {
		key := "X-AnyConnect-Identifier-" + name
		count := 0
		for _, line := range strings.Split(wire.String(), "\r\n") {
			field, _, _ := strings.Cut(line, ":")
			if !strings.EqualFold(field, key) {
				continue
			}
			count++
			if line != key+": "+want {
				t.Fatalf("unexpected wire header %q, want %s: %s", line, key, want)
			}
		}
		if (want == "" && count != 0) || (want != "" && count != 1) {
			t.Fatalf("unexpected %s count: %d (want value %q)", key, count, want)
		}
	}
}

func TestClientIdentityHeaders(t *testing.T) {
	oldConfig := base.Cfg
	base.Cfg = &base.ClientConfig{}
	defer func() { base.Cfg = oldConfig }()
	if _, ok := any(base.Cfg).(interface {
		SetXDialIdentity(string, string, string, string)
	}); !ok {
		t.Skip("requires patched sslcon")
	}
	clientVersionMu.Lock()
	oldHost, oldVersion, oldSet := hostIdentity, clientVersion, clientVersionSet
	clientVersionMu.Unlock()
	defer func() {
		clientVersionMu.Lock()
		hostIdentity, clientVersion, clientVersionSet = oldHost, oldVersion, oldSet
		clientVersionMu.Unlock()
	}()
	prefix := "AnyConnect XDial"
	linuxPlatform := "linux"
	if strconv.IntSize == 64 {
		linuxPlatform = "linux-64"
	}
	for _, tc := range []struct {
		os               string
		kind             DeviceType
		platform, device string
	}{
		{"macOS", DeviceDesktop, "mac-intel", "Mac"},
		{"Windows", DeviceDesktop, "win", "PC"},
		{"Linux", DeviceDesktop, linuxPlatform, "PC"},
		{"iOS", DevicePhone, "apple-ios", "iPhone"},
		{"iPadOS", DeviceTablet, "apple-ios", "iPad"},
		{"tvOS", DeviceTV, "apple-tvos", "AppleTV"},
		{"Android", DevicePhone, "android", "Phone"},
		{"Android", DeviceTablet, "android", "Tablet"},
		{"Android", DeviceTV, "android", "TV"},
		{"OpenHarmony", DeviceTV, "openharmony", "TV"},
		{"OpenHarmony", DeviceWatch, "openharmony", "Watch"},
		{"OpenHarmony", DeviceCar, "openharmony", "Car"},
		{"OpenHarmony", DeviceXR, "openharmony", "XR"},
		{"OpenHarmony", DeviceUnknown, "openharmony", ""},
		{"OpenHarmony", DevicePhone, "openharmony", "Phone"},
		{"OpenHarmony", DeviceTablet, "openharmony", "Tablet"},
		{"OpenHarmony", DeviceDesktop, "openharmony", "PC"},
		{"OpenHarmony", "Phone\r\nInjected: yes", "openharmony", ""},
		{"bad\r\nInjected: yes", DeviceDesktop, "", ""},
	} {
		t.Run(tc.os+string(tc.kind), func(t *testing.T) {
			SetClientIdentity("v1.2.3", tc.os, "99.8.7", tc.kind)
			id := CurrentClientIdentity()
			if id.DeviceType != NormalizeDeviceType(string(tc.kind)) {
				t.Fatalf("device = %q, input %q", id.DeviceType, tc.kind)
			}
			if id.AppName != "XDial" || id.PlatformVersion != "99.8.7" || id.Architecture != runtime.GOARCH || id.BuildPlatform != runtime.GOOS {
				t.Fatal(id)
			}
			ua := prefix + "/1.2.3"
			if tc.platform != "" {
				ua += " (" + tc.os + ")"
			}
			for _, enabled := range []bool{false, true, false} {
				if err := configureAnyConnectClient(false, enabled); err != nil {
					t.Fatal(err)
				}
				req, _ := http.NewRequest("POST", "https://vpn.example", nil)
				utils.SetCommonHeader(req)
				wantPlatform := ""
				if enabled {
					wantPlatform = tc.platform
				}
				checkWireIdentity(t, req.Header, wantPlatform, tc.device)
				if req.UserAgent() != ua {
					t.Fatalf("platform enabled=%v: unexpected headers: %v", enabled, req.Header)
				}
			}
		})
	}
	const maxVersion = 63 - len("AnyConnect XDial/ (OpenHarmony)")
	for _, tc := range []struct{ version, want string }{
		{"0.9.14-beta.1", "AnyConnect XDial/0.9.14-beta.1 (OpenHarmony)"},
		{strings.Repeat("1", maxVersion), prefix + "/" + strings.Repeat("1", maxVersion) + " (OpenHarmony)"},
		{strings.Repeat("1", maxVersion+1), "AnyConnect XDial (OpenHarmony)"},
		{"bad\r\nInjected: yes", "AnyConnect XDial (OpenHarmony)"},
		{"", "AnyConnect XDial (OpenHarmony)"},
	} {
		SetClientIdentity(tc.version, "OpenHarmony", "5.0", DevicePhone)
		if err := configureAnyConnectClient(false, false); err != nil {
			t.Fatal(err)
		}
		req, _ := http.NewRequest("CONNECT", "https://vpn.example", nil)
		utils.SetCommonHeader(req)
		checkWireIdentity(t, req.Header, "", "Phone")
		if got := req.UserAgent(); got != tc.want || len(got) > 63 {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
	}
}

func TestClientIdentityBuildIsIndependentOfPlatform(t *testing.T) {
	id := ClientIdentity{BuildPlatform: "android", Architecture: "arm64", Platform: "OpenHarmony", DeviceType: DevicePhone}
	if system, platform, device := anyConnectLabels(id); system != "OpenHarmony" || platform != "openharmony" || device != "Phone" {
		t.Fatal(system, platform, device)
	}
	id.Platform = "Linux"
	if _, platform, _ := anyConnectLabels(id); platform != "linux-64" {
		t.Fatal(platform)
	}
}

func TestDeviceTypeNormalization(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  DeviceType
	}{
		{"desktop", DeviceDesktop}, {"Mac", DeviceDesktop}, {"PC", DeviceDesktop}, {"2in1", DeviceDesktop},
		{"Phone", DevicePhone}, {"TABLET", DeviceTablet}, {"TV", DeviceTV}, {"watch", DeviceWatch}, {"wearable", DeviceWatch},
		{"car", DeviceCar}, {"XR", DeviceXR}, {"", DeviceUnknown}, {"unknown", DeviceUnknown},
		{"AppleTV14,1", DeviceUnknown}, {"tv\r\nOther: value", DeviceUnknown},
	} {
		if got := NormalizeDeviceType(tc.input); got != tc.want || string(got) != strings.ToLower(string(got)) || NormalizeDeviceType(string(got)) != got {
			t.Errorf("NormalizeDeviceType(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestAnyConnectCompatibilityDefaults(t *testing.T) {
	for _, tc := range []struct{ version, want string }{{"", "4.10.07062"}, {"custom", "custom"}} {
		cfg := &base.ClientConfig{AgentVersion: tc.version, NoDTLS: true, NoTUN: true}
		ApplyAnyConnectCompatibility(cfg)
		if !cfg.CiscoCompat || cfg.AgentName != "AnyConnect" || cfg.AgentVersion != tc.want || !cfg.NoDTLS || !cfg.NoTUN {
			t.Fatalf("unexpected compatibility settings: %+v", cfg)
		}
	}
}
