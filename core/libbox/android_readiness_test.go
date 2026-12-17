//go:build !windows

package libbox

import (
	"strings"
	"testing"
)

func TestAndroidReadinessNeverTreatsUnauthenticatedCoreAsConnected(t *testing.T) {
	l := &Libbox{running: true}
	direct := `{"lines":[{"id":"direct","type":"direct","enabled":true}],"scenarios":[{"id":"s","default_line_id":"direct"}],"active_scenario_id":"s"}`
	if ready, err := l.AndroidSessionReady(direct, 1000); err == nil || ready {
		t.Fatal("missing network generation accepted")
	}
	l.running = false
	if ready, err := l.AndroidSessionReady(direct, 1000); err == nil || ready {
		t.Fatal("stopped session became ready")
	}
	l.running = true
	tail := `{"lines":[{"id":"tail","type":"tailscale","enabled":true,"tailscale_exit_node":"100.64.0.8"}],"scenarios":[{"id":"s","default_line_id":"tail"}],"active_scenario_id":"s"}`
	if ready, err := l.AndroidSessionReady(tail, 1000); err == nil || ready {
		t.Fatal("absent Tailscale runtime became connected")
	}
	noExit := strings.Replace(tail, `,"tailscale_exit_node":"100.64.0.8"`, "", 1)
	if ready, err := l.AndroidSessionReady(noExit, 1000); ready || err == nil || !strings.Contains(err.Error(), "exit node") {
		t.Fatalf("empty exit did not fail immediately: %v %v", ready, err)
	}
}
