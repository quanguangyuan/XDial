package main

import (
	"strings"
	"testing"
)

func TestSystemSelection(t *testing.T) {
	c := pagedLineCatalog()
	c.lines[27].server = "gateway.example.test:8443"
	c.lines[27].protected = true
	sel := c.systemSelection(false)
	review, err := sel.review(c, false)
	if err != nil || sel.server != "gateway.example.test:8443" || !strings.Contains(review, "F2 #1") || !strings.Contains(review, "F3 #28") || !strings.Contains(review, sel.server) {
		t.Fatal("wrong line review")
	}
	if c.systemSelection(true).server != "" {
		t.Fatal("sample gateway")
	}
	if _, err := sel.review(c, true); err != errChanged {
		t.Fatal("stale sample")
	}
	for _, edit := range []func(*catalog){
		func(c *catalog) { c.revision[0]++ },
		func(c *catalog) { c.active = "other" },
		func(c *catalog) { c.lines[27].enabled = false },
		func(c *catalog) { c.lines[27].insecure = true },
		func(c *catalog) { c.lines[27].server = "other.example.test" },
		func(c *catalog) { c.lines[27].kind = "trojan" },
		func(c *catalog) { c.lines[27].server = "https://wrong.test/" },
		func(c *catalog) { c.lines[27].id = "new"; c.scenes[0].vpnID = "new" },
	} {
		fresh := pagedLineCatalog()
		fresh.lines[27] = c.lines[27]
		edit(&fresh)
		if _, err := sel.review(fresh, false); err != errChanged {
			t.Fatal("stale selection accepted")
		}
	}
	manual := catalog{}.systemSelection(false)
	if msg, e := manual.review(catalog{}, false); e != nil || manual.server != "" || strings.Contains(msg, "gateway.example.test") {
		t.Fatal("manual mode")
	}
}

func TestSystemGatewayRecord(t *testing.T) {
	longest := strings.Repeat(strings.Repeat("a", 63)+".", 3) + strings.Repeat("z", 61) + ":65535"
	for _, server := range []string{"gateway.example.test:8443", "10.20.30.40", longest} {
		b, e := encodeGateway(server)
		if e != nil {
			t.Fatal(e)
		}
		if v, e := b.decode(); v != server || e != nil {
			t.Fatal("gateway not preserved")
		}
		key := systemSignalID("nonce", server)
		if strings.Contains(key, server) || key == systemSignalID("other", server) || key == systemSignalID("nonce", "") || key == systemSignalID("nonce", "other.test") {
			t.Fatal("missing session binding")
		}
	}
	for _, s := range []string{"", "gateway.test\x00hidden", "name@host", "test.invalid/path", "127.1", longest + "1"} {
		if _, e := encodeGateway(s); e == nil {
			t.Fatal("invalid gateway accepted")
		}
	}
	b, _ := encodeGateway("gateway.example.test")
	b[len(b)-1] = 1
	if _, e := b.decode(); e == nil {
		t.Fatal("nonzero padding accepted")
	}
	for i := range b {
		b[i] = 'a'
	}
	if _, e := b.decode(); e == nil {
		t.Fatal("unterminated record accepted")
	}
}
