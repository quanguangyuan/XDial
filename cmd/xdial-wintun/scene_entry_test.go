package main

import "testing"

// Standard mode never offers the single-target online comparison: every
// entry asks to disconnect first while a connection is starting, online or
// stopping, and offers the chooser once it can start again.
func TestSceneEntryStandardMode(t *testing.T) {
	for _, phase := range []trayPhase{trayStarting, trayOnline, trayStopping, trayUnverified} {
		v := trayView{phase: phase}
		for _, rules := range []bool{false, true} {
			if got := sceneEntryAction(true, v, rules); got != sceneDisconnectFirst {
				t.Fatalf("phase %d rules %v: action %d", phase, rules, got)
			}
			if label := sceneMenuLabel(true, v, rules); label != "选择场景…　F2" {
				t.Fatalf("phase %d: label %q", phase, label)
			}
		}
	}
	for _, phase := range []trayPhase{trayIdle, trayFailed} {
		if got := sceneEntryAction(true, trayView{phase: phase}, false); got != sceneChoose {
			t.Fatalf("phase %d: action %d", phase, got)
		}
	}
	if errSceneConnected.Error() == errSwitchExpired.Error() {
		t.Fatal("standard mode must not report a state change")
	}
}

func TestSceneEntryLegacyTargetMode(t *testing.T) {
	online := trayView{phase: trayOnline}
	if sceneEntryAction(false, online, false) != sceneOnlineCompare || sceneMenuLabel(false, online, false) != "比较与切换场景…　F2" {
		t.Fatal("legacy online comparison changed")
	}
	if sceneEntryAction(false, online, true) != sceneRulesPolicy || sceneMenuLabel(false, online, true) != "当前网段策略…　F2" {
		t.Fatal("legacy rules policy changed")
	}
	if sceneEntryAction(false, trayView{phase: trayStarting}, false) != sceneLocked {
		t.Fatal("legacy starting state changed")
	}
}
