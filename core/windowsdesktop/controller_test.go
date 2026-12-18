package windowsdesktop

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLibraryRoundTripRejectsTamper(t *testing.T) {
	dir := t.TempDir()
	keys := &MemoryKeys{}
	store, err := LoadOrCreate(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Runtime(); err != nil {
		t.Fatal(err)
	}
	other := &MemoryKeys{}
	if _, err = Load(dir, other); err == nil {
		t.Fatal("wrong key decrypted the library")
	}
	path := filepath.Join(dir, LibraryFileName)
	sealed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sealed[len(sealed)-1] ^= 1
	if err = os.WriteFile(path, sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(dir, keys); err == nil {
		t.Fatal("tampered library was accepted")
	}
	if _, err = LoadOrCreate(dir, keys); err == nil {
		t.Fatal("unreadable library was recreated")
	}
}

func TestSelectScenarioWhileDisconnectedDoesNotDial(t *testing.T) {
	store := newStore(t)
	fake := &fakeService{err: errors.New("down")}
	controller := New(store, fake)
	id := activeID(t, store)
	view, err := controller.SelectScenario(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if view.ServiceUp {
		t.Fatal("missing service looked available")
	}
	for _, op := range fake.ops {
		if op != "status" {
			t.Fatalf("disconnected selection mutated the service: %v", fake.ops)
		}
	}
}

func TestConnectSendsProfileNotPathAndShowsIngressUnavailable(t *testing.T) {
	store := newStore(t)
	fake := &fakeService{status: Status{
		Instance: "inst", Revision: 3,
		Connection:   json.RawMessage(`{"desired":false,"phase":"disconnected"}`),
		Ingress:      "unavailable",
		IngressScope: "wfp-absent",
	}}
	fake.onCall = func(op string, profile string) (string, Status) {
		if strings.Contains(profile, `\\`) || strings.Contains(profile, `"pid"`) {
			t.Fatalf("profile carried a path or identity claim: %s", profile)
		}
		if op == "connect" && (len(profile) == 0 || profile[0] != '{') {
			t.Fatalf("connect profile = %q", profile)
		}
		return "ingress_unavailable", fake.status
	}
	controller := New(store, fake)
	view, err := controller.Connect(context.Background())
	if err == nil || view.Code != "ingress_unavailable" {
		t.Fatalf("view=%+v err=%v", view, err)
	}
	if !strings.Contains(view.IngressText(), "流量没有被接管") {
		t.Fatalf("ingress text %q", view.IngressText())
	}
	if len(fake.ops) == 0 || fake.ops[0] != "status" || fake.ops[1] != "connect" {
		t.Fatalf("ops %v", fake.ops)
	}
}

func TestDisconnectOmitsProfile(t *testing.T) {
	store := newStore(t)
	fake := &fakeService{status: Status{Instance: "inst", Revision: 1, Connection: json.RawMessage(`{"desired":true,"phase":"connected"}`), Ingress: "unavailable", IngressScope: "wfp-absent"}}
	fake.onCall = func(op, profile string) (string, Status) {
		if op == "disconnect" && profile != "" {
			t.Fatalf("disconnect sent a profile")
		}
		next := fake.status
		next.Connection = json.RawMessage(`{"desired":false,"phase":"disconnected"}`)
		return "ok", next
	}
	view, err := New(store, fake).Disconnect(context.Background())
	if err != nil || view.Desired || view.Phase != "disconnected" {
		t.Fatalf("view=%+v err=%v", view, err)
	}
}

func TestCleanupActionsTrackServiceState(t *testing.T) {
	ctx := context.Background()
	fake := &fakeService{status: Status{
		Instance: "inst", Revision: 8, CleanupRequired: true,
		Ingress: "unavailable", IngressScope: "wfp-absent",
	}}
	controller := New(newStore(t), fake)
	seen := controller.Snapshot(ctx)
	if seen.Code != "cleanup_required" || seen.StatusText() != "待清理" || seen.ActionText() != "重试清理" || seen.CanConnect() || !seen.CanDisconnect() {
		t.Fatalf("cleanup action unavailable: %+v", seen)
	}
	if _, err := controller.SelectFromView(ctx, "other", seen); OutcomeCode(seen, err) != "cleanup_required" {
		t.Fatalf("switch during cleanup: %v", err)
	}
	fake.onCall = func(operation, profile string) (string, Status) {
		if operation != "disconnect" || profile != "" {
			t.Fatalf("unexpected cleanup request %q", operation)
		}
		return "ok", Status{Instance: "inst", Revision: 9, Ingress: "ready", IngressScope: "wfp"}
	}
	view, err := controller.DisconnectFromView(ctx, seen)
	if err != nil || !view.CanConnect() || view.CanDisconnect() || view.ActionText() != "连接" {
		t.Fatalf("cleanup result %+v err=%v", view, err)
	}
}

func TestStaleCleanupDoesNotDisconnectReplacement(t *testing.T) {
	ctx := context.Background()
	fake := &fakeService{status: Status{Instance: "inst", Revision: 8, Ingress: "ready", IngressScope: "wfp",
		Connection: json.RawMessage(`{"desired":true,"phase":"connected"}`), CleanupRequired: true}}
	controller := New(newStore(t), fake)
	seen := controller.Snapshot(ctx)
	if seen.StatusText() != "待清理" || seen.ActionText() != "断开并清理" || seen.CanConnect() || !seen.CanDisconnect() {
		t.Fatalf("unsafe pending state: %+v", seen)
	}
	fake.status.Revision++
	fake.status.CleanupRequired = false
	fake.ops = nil
	fake.onCall = func(operation, profile string) (string, Status) {
		t.Fatal("cleanup reached the replacement session")
		return "", Status{}
	}
	view, err := controller.DisconnectFromView(ctx, seen)
	if OutcomeCode(view, err) != "revision_conflict" || view.StatusText() != "已连接" || len(fake.ops) != 1 || fake.ops[0] != "disconnect" {
		t.Fatalf("stale cleanup result %+v ops=%v err=%v", view, fake.ops, err)
	}
}

func TestRevisionConflictRetriesOnce(t *testing.T) {
	store := newStore(t)
	fake := &fakeService{status: Status{Instance: "inst", Revision: 8, Connection: json.RawMessage(`{"desired":false,"phase":"disconnected"}`), Ingress: "unavailable", IngressScope: "wfp-absent"}}
	calls := 0
	fake.onCall = func(op, profile string) (string, Status) {
		calls++
		if calls == 1 {
			return "revision_conflict", fake.status
		}
		next := fake.status
		next.Revision = 9
		next.Connection = json.RawMessage(`{"desired":true,"phase":"waiting_network"}`)
		return "waiting_network", next
	}
	view, err := New(store, fake).Connect(context.Background())
	if err != nil || view.Phase != "waiting_network" || calls != 2 {
		t.Fatalf("view=%+v err=%v calls=%d", view, err, calls)
	}
}

type fakeService struct {
	status Status
	err    error
	ops    []string
	onCall func(op, profile string) (string, Status)
}

func (f *fakeService) Status(context.Context) (Status, error) {
	f.ops = append(f.ops, "status")
	if f.err != nil {
		return Status{}, f.err
	}
	return f.status, nil
}

func (f *fakeService) Call(_ context.Context, operation string, status Status, profile string) (string, Status, error) {
	f.ops = append(f.ops, operation)
	if status.Instance != f.status.Instance {
		return "", Status{}, errors.New("instance")
	}
	if status.Revision != f.status.Revision {
		return "revision_conflict", f.status, nil
	}
	code, next := f.onCall(operation, profile)
	return code, next, nil
}

func newStore(t *testing.T) *Store {
	t.Helper()
	store, err := LoadOrCreate(t.TempDir(), &MemoryKeys{})
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func activeID(t *testing.T, store *Store) string {
	t.Helper()
	scenes, err := store.Scenarios()
	if err != nil || len(scenes) == 0 {
		t.Fatalf("scenarios: %v %v", err, scenes)
	}
	for _, scene := range scenes {
		if scene.Active {
			return scene.ID
		}
	}
	return scenes[0].ID
}

func TestLoadOrCreateCreatesMissingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing", "configuration")
	store, err := LoadOrCreate(dir, &MemoryKeys{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Runtime(); err != nil {
		t.Fatal(err)
	}
}

func TestImportConvertsTwoSingBoxDocuments(t *testing.T) {
	store := newStore(t)
	raw := `{"outbounds":[{"type":"direct","tag":"direct"},{"type":"trojan","tag":"node","server":"192.0.2.10","server_port":443,"password":"test-only","tls":{"enabled":true,"server_name":"proxy.example"}}],"route":{"final":"direct"}}`
	if err := store.ImportProfile(raw, "文档"); err != nil {
		t.Fatal(err)
	}
	second := `{"outbounds":[{"type":"direct","tag":"direct"},{"type":"trojan","tag":"node2","server":"192.0.2.11","server_port":443,"password":"test-only","tls":{"enabled":true,"server_name":"proxy.example"}}],"route":{"final":"direct"}}`
	if err := store.ImportProfile(second, "第二份"); err != nil {
		t.Fatalf("second import: %v", err)
	}
	runtime, err := store.Runtime()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(runtime, "192.0.2.10") || !strings.Contains(runtime, "192.0.2.11") {
		t.Fatalf("imported resources missing: %s", runtime)
	}
}

func TestScenarioAccountFollowsReferencedVPN(t *testing.T) {
	runtime := `{"active_scenario_id":"a","lines":[
{"id":"direct","name":"","type":"direct","enabled":true},
{"id":"vpn-a","name":"A","type":"vpn","enabled":true,"vpn_username":"alice"},
{"id":"vpn-b","name":"B","type":"vpn","enabled":true,"vpn_username":"bob"}],
"scenarios":[
{"id":"a","name":"A","default_line_id":"direct","bindings":[{"rule_set_id":"r","line_id":"vpn-b"}]},
{"id":"d","name":"D","default_line_id":"direct","bindings":[]},
{"id":"v","name":"V","default_line_id":"vpn-a","bindings":[{"rule_set_id":"r","line_id":"vpn-b"}]}]}`
	scenes, err := scenariosFromRuntime(runtime)
	if err != nil || len(scenes) != 3 {
		t.Fatal(err, scenes)
	}
	want := []string{"bob", "", "alice"}
	for i, scene := range scenes {
		if scene.AccountUser != want[i] {
			t.Fatalf("%s account %q, want %q", scene.ID, scene.AccountUser, want[i])
		}
	}
	if scenes[1].AccountName != "" || scenes[1].LineName != "直连" {
		t.Fatalf("direct scenario %+v", scenes[1])
	}
}
