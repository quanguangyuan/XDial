package windowsdesktop

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/kafeifei/xdial/core/config"
	"testing"
)

func TestScenarioSelectionTransaction(t *testing.T) {
	for _, mode := range []string{"offline", "missing-pipe", "ok", "ingress_unavailable", "waiting_network", "revision_conflict", "changed", "lost-pipe"} {
		t.Run(mode, func(t *testing.T) {
			store := newStore(t)
			library, err := config.NewProfileLibrary(`{"lines":[{"id":"direct","type":"direct","enabled":true}],"scenarios":[{"id":"a","name":"A","default_line_id":"direct"},{"id":"b","name":"B","default_line_id":"direct"}],"active_scenario_id":"a"}`)
			if err != nil {
				t.Fatal(err)
			}
			if err = store.Save(library); err != nil {
				t.Fatal(err)
			}
			old := activeID(t, store)
			scenes, _ := store.Scenarios()
			target := ""
			for _, s := range scenes {
				if !s.Active {
					target = s.ID
				}
			}
			if target == "" {
				t.Fatal("missing other scenario")
			}
			service := &fakeService{status: Status{Instance: "service", Revision: 1, Connection: json.RawMessage(`{"desired":true,"phase":"connected"}`), Ingress: "ready", IngressScope: "wfp"}}
			if mode == "offline" {
				service.status.Connection = json.RawMessage(`{"desired":false,"phase":"disconnected"}`)
			}
			if mode == "missing-pipe" {
				service.err = errors.New("absent")
			}
			ctrl := New(store, service)
			ctx := context.Background()
			seen := ctrl.Snapshot(ctx)
			if mode == "changed" {
				service.status.Revision++
			}
			if mode == "lost-pipe" {
				service.err = errors.New("closed")
			}
			calls := 0
			service.onCall = func(op, profile string) (string, Status) {
				calls++
				var body map[string]any
				if op != "switch" || json.Unmarshal([]byte(profile), &body) != nil || body["active_scenario_id"] != target || activeID(t, store) != old {
					t.Fatal("switch did not preserve previous choice until its reply")
				}
				return mode, service.status
			}
			view, err := ctrl.SelectFromView(ctx, target, seen)
			saved := mode == "ok" || mode == "offline" || mode == "missing-pipe"
			if (err == nil) != saved || (activeID(t, store) == target) != saved {
				t.Fatalf("scene=%s err=%v", activeID(t, store), err)
			}
			expected := 1
			if mode == "changed" || mode == "offline" || mode == "missing-pipe" || mode == "lost-pipe" {
				expected = 0
			}
			if calls != expected {
				t.Fatalf("calls=%d", calls)
			}
			if mode == "missing-pipe" && view.ServiceUp {
				t.Fatal("absent pipe looked available")
			}
		})
	}
}
func TestInvalidSelectionPreservesConnectedView(t *testing.T) {
	store := newStore(t)
	service := &fakeService{status: Status{Instance: "fixture", Revision: 7, Connection: json.RawMessage(`{"desired":true,"phase":"connected"}`), Ingress: "ready", IngressScope: "wfp"}}
	ctrl := New(store, service)
	ctx := context.Background()
	seen := ctrl.Snapshot(ctx)
	got, err := ctrl.SelectFromView(ctx, "missing", seen)
	if err == nil || !got.ServiceUp || !got.Desired || got.Phase != "connected" || got.Revision != 7 {
		t.Fatalf("failed choice lost service snapshot: phase=%s revision=%d err=%v", got.Phase, got.Revision, err)
	}
}
