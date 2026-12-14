package tunnel

import (
	"context"
	"errors"

	"github.com/kafeifei/xdial/core/engine"
	"sslcon/auth"
	"sslcon/session"
)

// Connect authenticates once while holding the process-wide transport slot.
// The caller supplies the platform's socket policy through the client. A
// successful connection stays with the lease after the control request ends.
func Connect(ctx context.Context, client *engine.VPNClient, cfg engine.VPNConfig) (*Lease, error) {
	if client == nil || cfg.AllowInsecure {
		return nil, errors.New("a certificate-verifying VPN client is required")
	}
	return Start(ctx, func(context.Context) (*session.ConnSession, error) {
		cfg.StrictLogin = true
		if _, err := client.Connect(cfg); err != nil {
			return nil, err
		}
		return client.Session(), nil
	}, func() {
		client.Disconnect()
		// sslcon keeps a process-wide profile and a second copy of a cookie
		// returned via HTTP. Do not leave either for the next service lease.
		auth.Prof.Username, auth.Prof.Password, auth.WebVpnCookie = "", "", ""
	})
}
