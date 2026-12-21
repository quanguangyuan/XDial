package engine

import (
	"errors"
	"sync/atomic"

	"sslcon/base"
)

// Opt-in is local to this host process. A missing setting must not select
// ocserv's mobile policy, even if we know the OS and device category.
var sendAnyConnectPlatform atomic.Bool

func SetAnyConnectPlatformHeader(enabled bool) {
	sendAnyConnectPlatform.Store(enabled)
}

// Only the AnyConnect adapter knows these compatibility labels. The compatibility
// version belongs to login XML. The UA advertises only the XDial version.
const (
	anyConnectAgentName            = "AnyConnect"
	anyConnectCompatibilityVersion = "4.10.07062"
	anyConnectAppleMobile          = "apple-ios"
	anyConnectMac                  = "mac-intel"
	anyConnectAndroid              = "android"
	anyConnectLinux                = "linux"
	anyConnectLinux64              = "linux-64"
	anyConnectWindows              = "win"
	// XDial extensions. Neither should select ocserv's mobile policy.
	anyConnectTVOS        = "apple-tvos"
	anyConnectOpenHarmony = "openharmony"
)

// ApplyAnyConnectCompatibility supplies the same defaults for normal and
// standalone Windows logins. Preserve a gateway-specific version if supplied.
func ApplyAnyConnectCompatibility(cfg *base.ClientConfig) {
	cfg.CiscoCompat = true
	cfg.AgentName = anyConnectAgentName
	if cfg.AgentVersion == "" {
		cfg.AgentVersion = anyConnectCompatibilityVersion
	}
}

// ApplyAnyConnectIdentity sets the same wire labels for the shared client and
// standalone Wintun authentication without changing their transport settings.
func ApplyAnyConnectIdentity(cfg *base.ClientConfig, sendPlatform bool) error {
	identityConfig, ok := any(cfg).(interface {
		SetXDialIdentity(version, system, platform, device string)
	})
	if !ok {
		return errors.New("AnyConnect runtime does not support the required client identity headers")
	}
	id := CurrentClientIdentity()
	system, platform, device := anyConnectLabels(id)
	if !sendPlatform {
		platform = ""
	}
	identityConfig.SetXDialIdentity(id.AppVersion, system, platform, device)
	return nil
}

// The runtime platform determines the gateway policy, even when the Go
// binary targets a different OS (e.g. OpenHarmony on android/arm64).
func anyConnectLabels(id ClientIdentity) (system, platform, device string) {
	switch id.Platform {
	case "macOS":
		return id.Platform, anyConnectMac, "Mac"
	case "iOS":
		return id.Platform, anyConnectAppleMobile, "iPhone"
	case "iPadOS":
		return id.Platform, anyConnectAppleMobile, "iPad"
	case "tvOS":
		return id.Platform, anyConnectTVOS, "AppleTV"
	case "Android":
		return id.Platform, anyConnectAndroid, anyConnectDeviceLabel(id.DeviceType)
	case "OpenHarmony":
		return id.Platform, anyConnectOpenHarmony, anyConnectDeviceLabel(id.DeviceType)
	case "Windows":
		return id.Platform, anyConnectWindows, "PC"
	case "Linux":
		platform = anyConnectLinux
		switch id.Architecture {
		case "amd64", "arm64", "riscv64", "loong64", "s390x", "ppc64", "ppc64le", "mips64", "mips64le":
			platform = anyConnectLinux64
		}
		return id.Platform, platform, "PC"
	}
	return "", "", ""
}

func anyConnectDeviceLabel(kind DeviceType) string {
	switch kind {
	case DeviceDesktop:
		return "PC"
	case DevicePhone:
		return "Phone"
	case DeviceTablet:
		return "Tablet"
	case DeviceTV:
		return "TV"
	case DeviceWatch:
		return "Watch"
	case DeviceCar:
		return "Car"
	case DeviceXR:
		return "XR"
	default:
		return ""
	}
}
