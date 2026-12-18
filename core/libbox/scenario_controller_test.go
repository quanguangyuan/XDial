package libbox

import "testing"

func TestRecordEngineError(t *testing.T) {
	c := NewConnectionController()
	c.RequestConnection(true)
	c.ObserveUnderlay("wifi")
	epoch := c.NextAttempt(0)
	if c.RecordEngineError(epoch, ErrCodeNetwork, true, 0) {
		t.Fatal("a network error during startup must not imply a runtime drop")
	}
	if !c.RecordEngineError(epoch, ErrCodeTransientNetwork, true, 0) {
		t.Fatal("transient startup error lost its retry")
	}
	c.CompleteAttempt(epoch, true, false, 0)
	for _, code := range []int64{ErrCodeState, ErrCodeConfig, ErrCodeEngine, 99} {
		if c.RecordEngineError(epoch, code, true, 1) {
			t.Fatalf("unexpected retry for code %d", code)
		}
	}
	if c.RecordEngineError(epoch, ErrCodeNetwork, false, 1) {
		t.Fatal("non-traffic session must not redial")
	}
	if !c.RecordEngineError(epoch, ErrCodeNetwork, true, 1) {
		t.Fatal("established line should redial")
	}
	c.RequestConnection(false)
	if c.RecordEngineError(epoch, ErrCodeNetwork, true, 2) {
		t.Fatal("a stopped session must not redial")
	}
}
