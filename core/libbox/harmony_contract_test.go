//go:build harmony && with_gvisor && !windows

package libbox

import (
	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/recovery"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
)

// Shared APIs used by Jchen-oss/XDial@2a8a304 under harmony/native.
// Pin main's readiness timeout. PrepareHarmonySwitch is branch-only and
// belongs with the future system MTU and switch integration.
type harmonyCore interface {
	SetNetworkInterfaces(string) error
	SetDefaultInterface(string, int)
	SetSocketProtector(SocketProtector) error
	SetStablePacketIngress(bool) error
	SetTunFD(int)
	SetTunOpener(TunOpener)
	PrepareAndroidConfig(profile, dns, base string, resolver AndroidServerResolver) (string, error)
	StartAndroidSession(profile, config string, resolver AndroidServerResolver) error
	AndroidPreparedSwitchReady(profile string, timeoutMS int) (bool, error)
	AbortPreparedSwitch() error
	CommitPreparedSwitch() error
	RetireCommittedSwitch() error
	TrafficTotals() string
	Stop() error
}

type harmonyScenarios interface {
	SelectScenario(string) (string, error)
	ProfileForProposal(int64) (string, error)
}

type harmonyRecovery interface {
	RequestConnection(bool)
	ObserveUnderlay(string)
	NetworkBecameReachable()
	NextAttempt(int64) int64
	CompleteAttempt(epoch int64, success, retryable bool, nowMS int64)
	RetryAfter(int64) int64
	Snapshot() string
}

// The host provides the socket protector and opens the system TUN.
type harmonyProtector struct{}

func (harmonyProtector) ProtectSocket(int) error { return nil }

var (
	_ SocketProtector        = harmonyProtector{}
	_ TunOpener              = (func(*tun.Options, option.TunPlatformOptions) (tun.Tun, error))(nil)
	_ func(Callback) *Libbox = New

	_ harmonyCore      = (*Libbox)(nil)
	_ harmonyScenarios = (*ScenarioController)(nil)
	_ harmonyRecovery  = (*recovery.ConnectionController)(nil)

	_ func(string, string, bool) (*ScenarioController, error) = NewScenarioController
	_ func() *recovery.ConnectionController                   = recovery.NewConnectionController
	_ func(error) bool                                        = recovery.IsTransient
	_ func([]byte) (*config.Profile, error)                   = config.ParseProfile
	_ func(*config.Profile) error                             = config.ValidateDocumentProfile
	_ func(*config.Profile) (*config.ConnectionPlan, error)   = config.BuildConnectionPlan

	// systemTunnel marks only the duplicate of the system-provided descriptor.
	_ = tun.Options{KnownPacketDevice: true}
)
