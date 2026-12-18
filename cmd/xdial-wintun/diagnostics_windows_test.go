package main

import (
	"crypto/rand"
	"golang.org/x/sys/windows"
	"testing"
	"time"
)

func TestDiagnosticSignals(t *testing.T) {
	var parent, worker traySession
	defer parent.close()
	defer worker.close()
	id := "diag-" + rand.Text()
	if err := parent.create(id); err != nil {
		t.Fatal(err)
	}
	if err := worker.signals(id, false); err != nil {
		t.Fatal(err)
	}
	var d diagnostics
	now := time.Now()
	d.record(requestLaunch, now)
	d.record(workerStarted, now)
	for _, h := range []windows.Handle{worker.verified, worker.starting, worker.ready} {
		if err := windows.SetEvent(h); err != nil {
			t.Fatal(err)
		}
	}
	parent.observe(&d, now)
	parent.observe(&d, now)
	if d.n != 5 || !d.seen(routeReady) || d.seen(cleanupVerified) {
		t.Fatal("missing or duplicated signal")
	}
	missing := d
	if missing.finish(0, now) != exitCleanup {
		t.Fatal("exit without cleanup")
	}
	if err := windows.SetEvent(worker.cleaned); err != nil {
		t.Fatal(err)
	}
	parent.observe(&d, now)
	if d.finish(exitLost, now) != exitLost || !d.seen(cleanupVerified) {
		t.Fatal("missing cleanup evidence")
	}
}
