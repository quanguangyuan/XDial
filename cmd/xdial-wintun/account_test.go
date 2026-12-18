package main

import "testing"

func TestAccountEntry(t *testing.T) {
	c := pagedLineCatalog()
	if c.accountServer(true) != "" || c.accountServer(false) != "hidden.invalid" {
		t.Fatal("wrong endpoint")
	}
	c.lines[27].insecure = true
	if c.accountServer(false) != "" {
		t.Fatal("unsafe account endpoint")
	}
	for _, server := range []string{"", "test.invalid@other.invalid", "https://test.invalid", "test.invalid:0", "test.invalid:65536", "test.invalid/path"} {
		if _, _, ok := loginEndpoint(server); ok {
			t.Fatal("invalid endpoint accepted")
		}
	}
	for s, want := range map[string]string{"test.invalid": "test.invalid:443", "test.invalid:8443": "test.invalid:8443"} {
		host, addr, ok := loginEndpoint(s)
		if !ok || host != "test.invalid" || addr != want {
			t.Fatal("wrong identity")
		}
	}
	if !accountHit(36, 404) || accountHit(30, 358) || accountHit(30, 447) {
		t.Fatal("overlap")
	}
}
