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
		return chooseGroupMembers(memberOptions{available: all}, func(items []menuItem) int {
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

func TestRouteMemberMenuUnavailable(t *testing.T) {
	options := memberOptions{available: []memberChoice{{"a", "Same", 2}}, blocked: []memberChoice{{"b", "Same · 循环引用", 1}}}
	step := 0
	ids := chooseGroupMembers(options, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 6
		case 2:
			if len(items) != 9 || !items[8].disabled || items[7].disabled {
				t.Fatal(items)
			}
			return 3
		case 3:
			return 2
		case 4:
			if len(items) != 8 || !items[7].checked || !items[6].disabled {
				t.Fatal(items)
			}
			return 0
		}
		t.Fatal("extra menu")
		return -1
	}, nil)
	if !slices.Equal(ids, []string{"a"}) {
		t.Fatal(ids)
	}
	options.available = nil
	ids = chooseGroupMembers(options, func(items []menuItem) int {
		if !items[0].disabled || !items[3].disabled || !items[6].checked || !items[7].disabled {
			t.Fatal(items)
		}
		return 7
	}, nil)
	if len(ids) != 0 {
		t.Fatal("blocked member selected")
	}
}

func TestRouteRemoveMenu(t *testing.T) {
	all := []memberChoice{{"a", "First", 1}, {"b", "Second", 2}, {"c", "Third", 3}}
	opts := removalChoices(groupRow{selected: "b", referenced: true}, all)
	if len(opts.blocked) != 1 || opts.blocked[0].id != "b" {
		t.Fatal(opts)
	}
	step, reviews := 0, 0
	ids := reviewGroupMembers(opts, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			if !items[9].disabled {
				t.Fatal(items)
			}
			return 1
		case 2:
			return 3
		case 3:
			return 1
		case 4:
			return 3
		case 5:
			return 0
		case 6:
			if !items[2].checked || len(items) != 9 || !items[7].checked || !items[8].checked {
				t.Fatal(items)
			}
			return 0
		}
		t.Fatal("extra menu")
		return -1
	}, func(q string) string {
		if q == "" {
			return "Third"
		}
		return "First"
	}, func(ids []string) bool { reviews++; return reviews == 2 })
	if !slices.Equal(ids, []string{"a", "c"}) || reviews != 2 {
		t.Fatal(ids)
	}
	opts = removalChoices(groupRow{automatic: true, referenced: true}, all)
	step = 0
	if chooseGroupMembers(opts, func(items []menuItem) int {
		step++
		if step == 1 {
			return 3
		}
		if !items[0].disabled {
			t.Fatal("empty referenced group")
		}
		return 0
	}, nil) != nil {
		t.Fatal("accepted empty group")
	}
}
