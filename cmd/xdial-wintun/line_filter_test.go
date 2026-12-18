package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestLineBrowserStructuredFilters(t *testing.T) {
	lib, c := lineBrowserGroupFixture(t)
	all := c.lineChoices()
	for q, want := range map[string]string{
		"状态=启用 协议=VMESS 引用=组": "q",
		"协议=vpn 引用=无 状态=停用":   "off",
		"状态=可拨 引用=未使用":        "free",
		"引用=下载":               "direct",
		"引用=默认 引用=映射 引用=组":    "g",
		"引用=默认 协议=trojan":     "",
		"引用=组 协议=trojan":      "p",
		"协议=tailscale 引用=映射":  "other",
		"引用=未知":               "", "状态=未知": "", "协议=": "", "one.invalid": "",
	} {
		rows := c.filterLines(all, q)
		if want == "" && len(rows) == 0 {
			continue
		}
		if len(rows) != 1 || rows[0].id != want || c.lines[rows[0].ordinal-1].id != want {
			t.Fatal(q, rows)
		}
	}
	rows := c.filterLines(all, "状态=可选 协议=vmess 引用=组")
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	query := fmt.Sprintf("#%d 协议=vmess 引用=有", rows[0].ordinal)
	opts := scopeGroupOptions(c.memberChoices(groupRow{}), c.filterLines(all, query))
	ids := chosenMembers(opts.available, map[string]bool{"p": true, "q": true})
	next := editTestApply(t, lib, catalogEdit{op: "groupFromLines", name: "Filtered", lineID: "q", memberIDs: ids})
	after, err := projectLibrary(next)
	if err != nil || strings.Join(after.groups[len(after.groups)-1].members, ",") != "q" {
		t.Fatal("scope")
	}
	c = groupBrowserFixture(t)
	rows = c.filterLines(c.lineChoices(), "状态=空组")
	if len(rows) != 1 || rows[0].id != "draft" || len(c.filterLines(rows, "状态=可选")) != 0 {
		t.Fatal(rows)
	}
}
