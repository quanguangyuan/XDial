package main

import (
	"strings"
	"testing"
)

func loginTestCatalog() catalog {
	c := pagedLineCatalog()
	c.automatic = true
	for _, i := range []int{3, 6, 16, 25, 29} {
		c.lines[i].kind = "vpn"
		c.lines[i].server = "other.example.test:8443"
	}
	c.lines[6].enabled = false
	c.lines[16].insecure = true
	c.lines[25].server = "bad/path"
	return c
}

func TestAccountLineChoices(t *testing.T) {
	c := loginTestCatalog()
	original := c.systemSelection(false)
	rows := c.accountLines(false)
	if len(rows) != 3 || rows[0].selection != original || !strings.Contains(rows[0].label, "#28") || !strings.Contains(rows[1].label, "#4") || !strings.Contains(rows[2].label, "#30") {
		t.Fatal("lost order or included unsafe line")
	}
	if rows[1].selection == rows[2].selection || rows[1].selection.server != rows[2].selection.server {
		t.Fatal("duplicate names and endpoints must retain identity")
	}
	sel := rows[2].selection
	msg, e := sel.review(c, false)
	if e != nil || !strings.Contains(msg, "仅本次") || !strings.Contains(msg, "#30") || !strings.Contains(msg, sel.server) || strings.Contains(msg, "#28") {
		t.Fatal("wrong temporary gateway review")
	}
	if original != c.systemSelection(false) || !c.automatic || c.active != "s" || len(c.accountLines(true)) != 0 || len(pagedLineCatalog().accountLines(false)) != 0 {
		t.Fatal("persisted override or sample gateway")
	}
	if _, e := sel.review(c, true); e != errChanged {
		t.Fatal("sample override accepted")
	}
	for _, edit := range []func(*catalog){
		func(c *catalog) { c.revision[0]++ }, func(c *catalog) { c.active = "other" }, func(c *catalog) { c.lines[29].enabled = false }, func(c *catalog) { c.lines[29].insecure = true }, func(c *catalog) { c.lines[29].server = "changed.example.test" }, func(c *catalog) { c.lines[29].id = "replaced" }, func(c *catalog) { c.scenes[0].vpnID = c.lines[29].id },
	} {
		fresh := loginTestCatalog()
		edit(&fresh)
		if _, err := sel.review(fresh, false); err != errChanged {
			t.Fatal("stale choice accepted")
		}
	}
	c.scenes[0].vpnID = ""
	rows = c.accountLines(false)
	if len(rows) != 4 || rows[0].selection.server != "" || !rows[2].selection.temporary || rows[2].selection.line != "28" {
		t.Fatal("manual fallback or eligible VPN lost")
	}
}

func TestAccountSelectionFromLine(t *testing.T) {
	c := loginTestCatalog()
	c.lines[29].remote = true
	original := c.systemSelection(false)
	rows := c.settingsRows(settingsLines)
	choices := c.accountLines(false)
	for i, n := range []int{28, 4, 30} {
		got := c.accountSelection(rows[n-1], false)
		if got != choices[i].selection || got.server == "" {
			t.Fatal("wrong row", n)
		}
		if _, err := got.review(c, false); err != nil {
			t.Fatal(err)
		}
		if c.accountSelection(rows[n-1], true) != (systemSelection{}) {
			t.Fatal("sample allowed")
		}
	}
	for _, r := range []memberChoice{{}, {id: "4", ordinal: 30}, {id: "30", ordinal: 31}, rows[4], rows[6], rows[16], rows[25]} {
		if c.accountSelection(r, false) != (systemSelection{}) {
			t.Fatal("ineligible row", r.ordinal)
		}
	}
	if c.systemSelection(false) != original || !c.automatic {
		t.Fatal("scene changed")
	}
	only := pagedLineCatalog()
	if sel := only.accountSelection(rows[27], false); sel != original || sel.temporary || len(only.accountLines(false)) != 0 {
		t.Fatal("single scene line lost")
	}
	c.scenes[0].vpnID = ""
	if sel := c.accountSelection(rows[27], false); !sel.temporary || sel != c.accountLines(false)[2].selection {
		t.Fatal("manual entry replaced line")
	}
}
