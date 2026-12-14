// Package tunnel owns a single sslcon transport and its user-space IP bridge.
// It does not select an exit, install system ingress, or expose a listener.
package tunnel

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"github.com/kafeifei/xdial/core/engine"
	"sslcon/session"
)

// sslcon's authentication and session state are process-wide. Reserve before
// the first call to the client, including while a handshake is in progress.
var occupied atomic.Bool
var ErrBusy = errors.New("another VPN transport is active")

type Lease struct {
	bridge     *engine.VPNBridge
	done       <-chan struct{}
	disconnect func()
	once       sync.Once
}

// Start owns disconnect after admission, including when connect fails. The
// request context bounds setup only. The returned lease owns the data path.
func Start(ctx context.Context, connect func(context.Context) (*session.ConnSession, error), disconnect func()) (*Lease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if connect == nil || disconnect == nil {
		return nil, errors.New("VPN transport requires setup and teardown")
	}
	if !occupied.CompareAndSwap(false, true) {
		return nil, ErrBusy
	}
	l := &Lease{disconnect: disconnect}
	committed := false
	defer func() {
		if !committed {
			l.Withdraw(context.Background())
		}
	}()
	conn, err := connect(ctx)
	if err != nil {
		return nil, err
	}
	if conn == nil || conn.CloseChan == nil || conn.PayloadIn == nil || conn.PayloadOutTLS == nil || conn.DtlsConnected == nil {
		return nil, errors.New("VPN transport is incomplete")
	}
	l.done = conn.CloseChan
	l.bridge, err = engine.NewVPNBridge(conn.VPNAddress, conn.MTU)
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-l.done:
		return nil, errors.New("VPN transport closed during setup")
	default:
	}
	l.bridge.Start(conn)
	committed = true
	return l, nil
}

func (l *Lease) Done() <-chan struct{} { return l.done }

// Bridge is for the in-process forwarding engine only.
func (l *Lease) Bridge() *engine.VPNBridge { return l.bridge }

func (l *Lease) Withdraw(context.Context) error {
	l.once.Do(func() {
		l.disconnect()
		if l.bridge != nil {
			l.bridge.Close()
		}
		occupied.Store(false)
	})
	return nil
}
