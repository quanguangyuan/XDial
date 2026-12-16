package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestSwitchBrowserEligibility(t *testing.T) {
	c, store := switchStore(t, "same.invalid")
	before, _ := store.Text()
	view := trayView{phase: trayOnline}
	b := c.switchBrowser(view)
	for i, sc := range c.scenes {
		_, err := c.proposeSwitch(view, sc.id)
		if b.eligibility[i] != err || strings.Contains(b.all[i].label, ".invalid") {
			t.Fatal(i, b.all[i])
		}
	}
	for _, tc := range []struct {
		query string
		reuse bool
		want  string
	}{
		{"", true, "first shared"}, {"#2,3", true, "shared"}, {"#2,3", false, "shared other"},
		{"默认=直连 映射=有", true, "shared"}, {"需重新登录", false, "other"}, {"#0", false, ""},
		{"#3", true, ""}, {"VPN=无", true, ""}, {"#2 VPN=" + c.lineNumbers()[c.selected().id], true, "shared"},
	} {
		rows, total := b.page(c, tc.query, tc.reuse, 0)
		var ids []string
		for _, r := range rows {
			ids = append(ids, r.id)
		}
		if strings.Join(ids, " ") != tc.want || total != len(ids) {
			t.Fatal(tc, ids)
		}
	}
	if after, _ := store.Text(); after != before || c.active != "first" || !c.automatic {
		t.Fatal("filter changed selection")
	}
}

func TestSwitchBrowserPaging(t *testing.T) {
	c, _ := switchStore(t, "same.invalid")
	for i := 6; i <= 30; i++ {
		c.scenes = append(c.scenes, sceneRow{id: fmt.Sprint(i), name: "同名", vpnID: "selected", defaultID: "selected"})
	}
	step := 0
	got, err := chooseOnlineScene(c, trayView{phase: trayOnline}, func() bool { return true }, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			if !items[7].checked || !items[4].disabled {
				t.Fatal(items)
			}
			return 1
		case 2:
			return 3
		case 3:
			if !items[3].checked || !strings.HasPrefix(items[7].title, "6. ") {
				t.Fatal(items)
			}
			return 5
		case 4:
			return 5
		case 5:
			if !items[5].disabled || !strings.HasPrefix(items[7].title, "30. ") {
				t.Fatal(items)
			}
			return 4
		case 6:
			return 7
		}
		t.Fatal("unexpected menu")
		return -1
	}, func(string) string { return "同名" })
	if err != nil || got.id != "18" || step != 6 {
		t.Fatal(got, step, err)
	}
}

func TestSwitchBrowserCancelAndExpiry(t *testing.T) {
	c, _ := switchStore(t, "same.invalid")
	for _, expire := range []string{"search", "selection", "cancel", "clear"} {
		live, step := true, 0
		got, err := chooseOnlineScene(c, trayView{phase: trayOnline}, func() bool { return live }, func(items []menuItem) int {
			step++
			switch step {
			case 1:
				return 1
			case 2:
				if len(items) != 6 || !strings.HasPrefix(items[5].title, "3. ") {
					t.Fatal(items)
				}
				if expire == "selection" {
					live = false
					return 5
				}
				if expire == "cancel" {
					return -1
				}
				return 3
			case 3:
				if !items[5].disabled || !items[3].checked {
					t.Fatal(items)
				}
				return 2
			case 4:
				if !items[2].disabled || !items[3].checked || len(items) != 7 {
					t.Fatal(items)
				}
				return 6
			}
			t.Fatal("unexpected menu")
			return -1
		}, func(string) string { live = expire != "search"; return "#3" })
		if expire == "clear" {
			if err != nil || got.id != "shared" {
				t.Fatal(got, err)
			}
			continue
		}
		if got.id != "" || expire == "cancel" && err != nil || expire != "cancel" && err != errSwitchExpired {
			t.Fatal(expire, got, err)
		}
	}
}
