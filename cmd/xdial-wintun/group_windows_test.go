package main

import (
	"slices"
	"testing"
)

// Exercise menu actions without opening a window or changing a real store.
func TestRouteMemberMenu(t *testing.T) {
	all := []memberChoice{{"a", "Alpha", 1}, {"b", "Beta", 2}, {"c", "Gamma", 3}}
	run := func(actions ...int) []string {
		t.Helper()
		return chooseGroupMembers(all, func(items []menuItem) int {
			if len(actions) == 0 {
				t.Fatal("extra menu")
			}
			i := actions[0]
			actions = actions[1:]
			if i >= len(items) || i >= 0 && items[i].disabled {
				t.Fatal("invalid action", i)
			}
			return i
		}, func(old string) string {
			if old == "" {
				return "beta"
			}
			return ""
		})
	}
	if !slices.Equal(run(9, 1, 3, 2, 0), []string{"b", "c"}) {
		t.Fatal("selection lost across filters")
	}
	if !slices.Equal(run(3, 4, 8, 0), []string{"b"}) {
		t.Fatal("clear")
	}
	if !slices.Equal(run(9, 7, 2, 7, 0), []string{"c"}) {
		t.Fatal("deselect")
	}
	if run(3, -1) != nil || run(3, 5) != nil {
		t.Fatal("cancel")
	}
}

func TestRouteMemberPreviewReadOnly(t *testing.T) {
	for _, tc := range []struct {
		locked, followed, enabled bool
		disabled                  []bool
	}{
		{true, false, true, []bool{true, true, true, true, false}},
		{false, true, true, []bool{false, true, true, true, false}},
		{false, false, false, []bool{true, false, false, false, false}},
	} {
		items := groupMemberActions(tc.locked, tc.followed, tc.enabled, 1, 3)
		if len(items) != len(tc.disabled) {
			t.Fatal("missing preview action")
		}
		for i, item := range items {
			if item.disabled != tc.disabled[i] {
				t.Fatal("unexpected edit permission", i)
			}
		}
	}
}
