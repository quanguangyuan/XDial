package main

import (
	"crypto/rand"
	"golang.org/x/sys/windows"
	"testing"
)

func TestSwitchSessionSignals(t *testing.T) {
	var s traySession
	if s.readyToSelect() {
		t.Fatal("empty session")
	}
	if err := s.create("switch-" + rand.Text()); err != nil {
		t.Fatal(err)
	}
	defer s.close()
	var err error
	s.proc, err = windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.readyToSelect() {
		t.Fatal("not ready")
	}
	if windows.SetEvent(s.ready) != nil || !s.readyToSelect() {
		t.Fatal("missing readiness")
	}
	if windows.SetEvent(s.stop) != nil || s.readyToSelect() {
		t.Fatal("stop ignored")
	}
	if windows.ResetEvent(s.stop) != nil || windows.SetEvent(s.proc) != nil || s.readyToSelect() {
		t.Fatal("exit ignored")
	}
}
