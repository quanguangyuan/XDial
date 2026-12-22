package engine

import (
	"runtime"
	"strings"
	"sync"
)

// DeviceType is a host form factor, independent of vendor and wire protocol.
type DeviceType string

const (
	DeviceUnknown DeviceType = "unknown"
	DeviceDesktop DeviceType = "desktop"
	DevicePhone   DeviceType = "phone"
	DeviceTablet  DeviceType = "tablet"
	DeviceTV      DeviceType = "tv"
	DeviceWatch   DeviceType = "watch"
	DeviceCar     DeviceType = "car"
	DeviceXR      DeviceType = "xr"
)

// NormalizeDeviceType accepts previous host labels and native HarmonyOS names.
// Unknown values must never become free-form device identifiers.
func NormalizeDeviceType(raw string) DeviceType {
	switch kind := DeviceType(strings.ToLower(raw)); kind {
	case DeviceDesktop, DevicePhone, DeviceTablet, DeviceTV, DeviceWatch, DeviceCar, DeviceXR:
		return kind
	case "mac", "pc", "2in1":
		return DeviceDesktop
	case "wearable":
		return DeviceWatch
	default:
		return DeviceUnknown
	}
}

// ClientIdentity describes the host, independently of any VPN protocol.
// BuildPlatform and Architecture describe the Go binary, not the host OS.
type ClientIdentity struct {
	AppName, AppVersion         string
	BuildPlatform, Architecture string
	Platform, PlatformVersion   string
	DeviceType                  DeviceType
}

// defaultClientVersion may be set via -ldflags -X. An explicit empty
// version still takes precedence over that build-time default.
var (
	defaultClientVersion string
	clientVersionMu      sync.RWMutex
	clientVersion        string
	clientVersionSet     bool
	hostIdentity         = ClientIdentity{DeviceType: DeviceUnknown}
)

func SetClientIdentity(version, platform, platformVersion string, deviceType DeviceType) {
	clientVersionMu.Lock()
	defer clientVersionMu.Unlock()
	clientVersion, clientVersionSet = version, true
	hostIdentity = ClientIdentity{Platform: platform, PlatformVersion: platformVersion, DeviceType: NormalizeDeviceType(string(deviceType))}
}

func SetClientVersion(version string) {
	clientVersionMu.Lock()
	defer clientVersionMu.Unlock()
	clientVersion, clientVersionSet = version, true
}

func ClientVersion() string { return CurrentClientIdentity().AppVersion }

func CurrentClientIdentity() ClientIdentity {
	clientVersionMu.RLock()
	defer clientVersionMu.RUnlock()
	id := hostIdentity
	id.AppName, id.AppVersion = "XDial", defaultClientVersion
	if clientVersionSet {
		id.AppVersion = clientVersion
	}
	id.BuildPlatform, id.Architecture = runtime.GOOS, runtime.GOARCH
	return id
}
