package main

import (
	"github.com/kafeifei/xdial/core/windowsdesktop"
	"testing"
)

func TestScenarioGesture(t *testing.T) {
	for _, tc := range []struct {
		name                                  string
		desired, active, answer, want, prompt bool
	}{
		{"offline", false, false, false, true, false}, {"cancel", true, false, false, false, true}, {"accept", true, false, true, true, true}, {"current", true, true, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			got := chooseScenario(windowsdesktop.View{Desired: tc.desired}, windowsdesktop.Scenario{Name: "办公", Active: tc.active}, func(name string) bool {
				called = true
				if name != "办公" {
					t.Fatal(name)
				}
				return tc.answer
			})
			if got != tc.want || called != tc.prompt {
				t.Fatalf("act=%v prompt=%v", got, called)
			}
		})
	}
}
