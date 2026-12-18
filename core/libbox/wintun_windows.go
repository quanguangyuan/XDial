//go:build windows

package libbox

import (
	"errors"
	"sync/atomic"

	"github.com/kafeifei/xdial/core/engine"
	"sslcon/session"
)

// The foreground Wintun client owns exactly one authenticated transport.
// Recovery callbacks must never turn a link failure into another login.
type foregroundVPN struct {
	client *engine.VPNClient
	used   atomic.Bool
}

func (v *foregroundVPN) Connect(cfg engine.VPNConfig) (*engine.VPNInfo, error) {
	if cfg.AllowInsecure || !v.used.CompareAndSwap(false, true) {
		return nil, errors.New("interactive login required")
	}
	cfg.StrictLogin = true
	return v.client.Connect(cfg)
}
func (v *foregroundVPN) Session() *session.ConnSession { return v.client.Session() }
func (v *foregroundVPN) Disconnect()                   { v.client.Disconnect() }

// NewWintunForeground uses the same protocol and routing engine as the other
// packet clients. Only this explicit entry point supplies a Windows TUN opener.
func NewWintunForeground(cb Callback, open TunOpener) *Libbox {
	return NewWintunForegroundWithControl(cb, open, nil)
}

// NewWintunForegroundWithControl applies the selected IPv4 uplink to tunnel sockets.
func NewWintunForegroundWithControl(cb Callback, open TunOpener, control func(int) error) *Libbox {
	l := New(cb)
	l.vpn = &foregroundVPN{client: engine.NewVPNClientWithSocketControl(control)}
	l.SetTunOpener(open)
	return l
}

func (l *Libbox) ForegroundSessionClosed() <-chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.session == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return l.session.CloseChan
}
