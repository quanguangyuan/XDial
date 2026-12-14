package tunnel

import (
	"context"
	"errors"
	"testing"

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
