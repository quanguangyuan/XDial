package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/windowsdesktop"
)

func switchLibrary(t *testing.T) string {
	t.Helper()
	lib, err := config.NewProfileLibrary(`{
 "lines":[{"id":"selected","type":"vpn","enabled":true,"name":"Lab","vpn_server":"vpn.example.invalid"},
 {"id":"b","type":"vpn","enabled":true,"name":"Lab","vpn_server":"vpn.example.invalid"},
 {"id":"off","type":"vpn","enabled":false,"vpn_server":"disabled.invalid"}],
 "rule_sets":[{"id":"r","type":"manual","enabled":true,"domains":["site.invalid"]}],
 "scenarios":[{"id":"first","name":"A","default_line_id":"selected"},
 {"id":"shared","name":"B","default_line_id":"direct","bindings":[{"rule_set_id":"r","line_id":"selected"}]},
 {"id":"other","name":"C","default_line_id":"b"},
 {"id":"direct-only","default_line_id":"direct"},
 {"id":"disabled","default_line_id":"off"}],"active_scenario_id":"first"}`)
	if err != nil {
		t.Fatal(err)
	}
	return editTestApply(t, lib, catalogEdit{op: "automatic", enabled: true})
}
func switchStore(t *testing.T, server string) (catalog, *windowsdesktop.Store) {
	t.Helper()
	lib := strings.ReplaceAll(switchLibrary(t), "vpn.example.invalid", server)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	store, err := windowsdesktop.LoadOrCreate(t.TempDir(), &windowsdesktop.MemoryKeys{})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Save(lib); err != nil {
		t.Fatal(err)
	}
	return c, store
}
func TestSwitchSelection(t *testing.T) {
	c, store := switchStore(t, "vpn.example.invalid")
	view := trayView{phase: trayOnline, since: time.Now()}
	initial := view
	for _, tc := range []struct {
		id   string
		want error
	}{{"other", errSwitchLogin}, {"direct-only", errSwitchUnavailable}, {"disabled", errSwitchUnavailable}, {"gone", errSwitchUnavailable}} {
		if _, e := c.proposeSwitch(view, tc.id); !errors.Is(e, tc.want) {
			t.Fatal(tc.id, e)
		}
	}
	for _, phase := range []trayPhase{trayIdle, trayStarting, trayStopping, trayFailed, trayUnverified} {
		if _, err := c.proposeSwitch(trayView{phase: phase}, "shared"); !errors.Is(err, errSwitchExpired) {
			t.Fatal("invalid phase")
		}
	}
	initialText, _ := store.Text()
	p, err := c.proposeSwitch(view, "shared")
	if err != nil {
		t.Fatal(err)
	}
	// Dropping a prepared choice at the confirmation dialog performs no save.
	if text, _ := store.Text(); text != initialText || !c.automatic || c.active != "first" {
		t.Fatal("preparation mutated state")
	}
	if _, err = c.commit(store, catalogEdit{op: "select", id: "shared"}, view); !errors.Is(err, errLocked) {
		t.Fatal("general edit opened")
	}
	on := func() bool { return true }
	for _, v := range []trayView{{phase: trayOnline, since: time.Now().Add(time.Minute)}, {phase: trayStopping, since: view.since}} {
		if _, e := p.confirm(c, v, store, on); !errors.Is(e, errSwitchExpired) {
			t.Fatal("stale session")
		}
	}
	checks := 0
	out, err := p.confirm(c, view, store, func() bool { checks++; return checks == 1 })
	if text, _ := store.Text(); !errors.Is(err, errSwitchExpired) || text != initialText || out.active != c.active || checks != 2 {
		t.Fatal("lost session committed")
	}
	out, err = p.confirm(c, view, store, on)
	if err != nil || out.active != "shared" || out.automatic || out.selected() != c.selected() || initial != view {
		t.Fatal("reuse", err)
	}
	text, _ := store.Text()
	if out.checkSnapshot(text) != nil || !strings.Contains(text, "site.invalid") {
		t.Fatal("invalid persisted choice")
	}
	if _, err = p.confirm(out, view, store, on); !errors.Is(err, errSwitchExpired) {
		t.Fatal("replayed proposal")
	}
	if _, err = p.confirm(c, view, store, on); !errors.Is(err, errChanged) {
		t.Fatal("stale snapshot")
	}
}

type failingSwitchStore struct {
	lib string
	err error
}

func (s failingSwitchStore) Text() (string, error) { return s.lib, nil }
func (s failingSwitchStore) Save(string) error     { return s.err }
func TestSwitchPersistenceFailure(t *testing.T) {
	c, store := switchStore(t, "vpn.example.invalid")
	lib, _ := store.Text()
	view := trayView{phase: trayOnline}
	p, err := c.proposeSwitch(view, "shared")
	if err != nil {
		t.Fatal(err)
	}
	for _, failure := range []error{windowsdesktop.ErrConflict, errors.New("private diagnostic")} {
		out, err := p.confirm(c, view, failingSwitchStore{lib, failure}, func() bool { return true })
		if err == nil || strings.Contains(err.Error(), "private") || out.active != c.active || out.revision != c.revision || !out.automatic {
			t.Fatal("failed save changed selection")
		}
		if errors.Is(failure, windowsdesktop.ErrConflict) && !errors.Is(err, errChanged) {
			t.Fatal("conflict lost")
		}
	}
}
