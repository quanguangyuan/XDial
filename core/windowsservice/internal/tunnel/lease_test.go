package tunnel

import (
	"context"
	"errors"
	"testing"

	"github.com/kafeifei/xdial/core/engine"
	"sslcon/session"
)

func TestReservationCoversSetupAndTeardown(t *testing.T) {
	ctx := t.Context()
	blocked := func() {
		_, err := Start(ctx, func(context.Context) (*session.ConnSession, error) {
			t.Fatal("concurrent start reached the shared client")
			return nil, nil
		}, func() { t.Fatal("busy start disconnected the active client") })
		if !errors.Is(err, ErrBusy) {
			t.Fatalf("busy result %v", err)
		}
	}
	refused := errors.New("fixture rejected")
	releases := 0
	for i := 1; i <= 2; i++ {
		_, err := Start(ctx, func(context.Context) (*session.ConnSession, error) { blocked(); return nil, refused }, func() { blocked(); releases++ })
		if !errors.Is(err, refused) || releases != i {
			t.Fatalf("setup %d err=%v releases=%d", i, err, releases)
		}
	}
}

func TestConnectRequiresCertificateVerification(t *testing.T) {
	for _, tc := range []struct {
		client   *engine.VPNClient
		insecure bool
	}{
		{nil, false}, {engine.NewVPNClient(), true},
	} {
		if lease, err := Connect(t.Context(), tc.client, engine.VPNConfig{AllowInsecure: tc.insecure}); lease != nil || err == nil || errors.Is(err, ErrBusy) {
			t.Fatal("invalid transport setup accepted")
		}
	}
}
