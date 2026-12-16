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
	browser := c.switchBrowser(trayView{phase: trayOnline})
	got, err := browser.choose(c, func() bool { return true }, func(items []menuItem) int {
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
		browser := c.switchBrowser(trayView{phase: trayOnline})
		got, err := browser.choose(c, func() bool { return live }, func(items []menuItem) int {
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

func TestSwitchReviewReturn(t *testing.T) {
	c, store := switchStore(t, "same.invalid")
	before, _ := store.Text()
	view := trayView{phase: trayOnline}
	live := func() bool { return true }
	step, reviews := 0, 0
	proposal, err := reviewOnlineScenes(c, view, false, live, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 1
		case 2:
			return 6 // other VPN
		case 3:
			if len(items) != 8 || !strings.HasPrefix(items[6].title, "3. 刚查看") || items[6].checked {
				t.Fatal(items)
			}
			return 7 // no VPN
		case 4:
			if strings.Contains(items[6].title, "刚查看") || !strings.HasPrefix(items[7].title, "4. 刚查看") {
				t.Fatal(items)
			}
			return 5
		}
		t.Fatal("unexpected menu")
		return -1
	}, func(string) string { return "#2,3,4" }, func(detail string, allowed bool) switchDecision {
		reviews++
		want := []string{errSwitchLogin.Error(), errSwitchUnavailable.Error(), "手动选择将关闭自动模式"}[reviews-1]
		if allowed != (reviews == 3) || !strings.Contains(detail, want) || strings.Contains(detail, ".invalid") {
			t.Fatal(detail)
		}
		if allowed {
			return switchAccept
		}
		return switchBack
	})
	if err != nil || proposal.to != "shared" || reviews != 3 {
		t.Fatal(proposal, err)
	}
	if after, _ := store.Text(); after != before {
		t.Fatal("review changed selection")
	}
	next, err := proposal.confirm(c, view, store, live)
	if err != nil || next.active != "shared" || next.automatic || next.selected() != c.selected() {
		t.Fatal("wrong scene saved", err)
	}
}

func TestSwitchReviewPreservesPage(t *testing.T) {
	c, _ := switchStore(t, "same.invalid")
	for i := 6; i <= 22; i++ {
		c.scenes = append(c.scenes, sceneRow{id: fmt.Sprint(i), name: "同名", vpnID: "selected", defaultID: "selected"})
	}
	step, reviews := 0, 0
	p, err := reviewOnlineScenes(c, trayView{phase: trayOnline}, true, func() bool { return true }, func(items []menuItem) int {
		step++
		switch step {
		case 1:
			return 1
		case 2:
			return 3
		case 3:
			return 5
		case 4:
			return 7
		case 5:
			if !items[3].checked || !strings.HasPrefix(items[7].title, "18. 刚查看") || items[7].checked || !items[5].disabled {
				t.Fatal(items)
			}
			return 8
		}
		t.Fatal("unexpected menu")
		return -1
	}, func(string) string { return "同名" }, func(detail string, allowed bool) switchDecision {
		reviews++
		if !allowed || !strings.Contains(detail, "仅更改内存示例") {
			t.Fatal(detail)
		}
		if reviews == 1 {
			return switchBack
		}
		return switchAccept
	})
	if err != nil || p.to != "19" || reviews != 2 {
		t.Fatal(p, err)
	}
}

func TestSwitchReviewGuards(t *testing.T) {
	c, _ := switchStore(t, "same.invalid")
	c.automatic = false
	for _, tc := range []struct {
		row      int
		decision switchDecision
		expired  bool
	}{
		{5, switchAccept, false}, {7, switchAccept, false}, {8, switchAccept, false},
		{6, switchCancel, false}, {6, switchBack, true}, {6, switchAccept, true},
	} {
		live, calls := true, 0
		p, err := reviewOnlineScenes(c, trayView{phase: trayOnline}, false, func() bool { return live }, func([]menuItem) int {
			calls++
			if calls > 1 {
				t.Fatal("stale menu")
			}
			return tc.row
		}, nil, func(_ string, allowed bool) switchDecision {
			if allowed != (tc.row == 6) {
				t.Fatal(tc)
			}
			live = !tc.expired
			return tc.decision
		})
		if p != (switchProposal{}) || tc.expired && err != errSwitchExpired || !tc.expired && err != nil {
			t.Fatal(tc, p, err)
		}
	}
}
