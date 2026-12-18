//go:build windows

package windowsservice

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/controlpipe"
	"github.com/kafeifei/xdial/core/windowsdesktop"
)

func desktopPolicy(t *testing.T) (Policy, windowsdesktop.Endpoint) {
	t.Helper()
	id, err := controlpipe.CurrentIdentity()
	if err != nil {
		t.Fatal(err)
	}
	name := "desktop-" + strings.ToLower(rand.Text())
	return Policy{Version: 1, Pipe: name, UserSID: id.UserSID, LogonSID: id.LogonSID}, windowsdesktop.Endpoint{Pipe: name, ServerSID: id.UserSID}
}

func TestWindowsDesktopPipeTunnel(t *testing.T) {
	exerciseDesktopTunnel(t, func(t *testing.T, s *Session) windowsdesktop.Service {
		policy, endpoint := desktopPolicy(t)
		service := &Service{session: s}
		server, err := controlpipe.Listen(policy.Pipe, controlpipe.Identity{UserSID: policy.UserSID, LogonSID: policy.LogonSID}, service.handlers())
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- server.Serve(t.Context()) }()
		t.Cleanup(func() {
			server.Close()
			select {
			case err := <-done:
				if err != nil && !errors.Is(err, context.Canceled) {
					t.Error(err)
				}
			case <-time.After(5 * time.Second):
				t.Error("control server did not stop")
			}
		})
		return endpoint
	})
}

// Open must keep the production absent-callout boundary even when the real
// desktop endpoint successfully authenticates to the pipe.
func TestWindowsDesktopPipeAbsentCallout(t *testing.T) {
	policy, endpoint := desktopPolicy(t)
	root := t.TempDir()
	path := filepath.Join(root, "policy.json")
	raw, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{root, path} {
		if err = grantCurrentUserOnly(p); err != nil {
			t.Fatal(err)
		}
	}
	service, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ctrl := windowsdesktop.New(testDesktopStore(t), endpoint)
	before := ctrl.Snapshot(ctx)
	if !before.ServiceUp || before.IngressScope != ingressScopeWFPAbsent || before.CanConnect() {
		t.Fatalf("unexpected initial status: %s %s", before.Code, before.IngressScope)
	}
	view, err := ctrl.Connect(ctx)
	if windowsdesktop.OutcomeCode(view, err) != CodeIngressUnavailable || !view.ServiceUp || view.Instance != before.Instance || view.Desired || view.Phase == "connected" || view.CanConnect() {
		t.Fatalf("absent callout: %s %s %v", view.Code, view.Phase, err)
	}
}
