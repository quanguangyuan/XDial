package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/kafeifei/xdial/core/windowsdesktop"
)

func TestCatalogSourceRemoval(t *testing.T) {
	extra := `{"id":"extra","name":"Local","profile":{"lines":[{"id":"unused","enabled":true,"type":"vpn","vpn_server":"private.invalid"}],"rule_sets":[{"id":"spare","enabled":true,"type":"manual"}]}}`
	lib := strings.Replace(strings.Replace(editFixture, `"profiles":[`, `"profiles":[`+extra+",", 1), `"editingProfileID":"local"`, `"editingProfileID":"extra"`, 1)
	for mode, text := range map[string]string{
		"last":      editFixture,
		"line":      strings.Replace(lib, `"default_line_id":"direct"`, `"default_line_id":"unused"`, 1),
		"rule":      strings.Replace(lib, `"rule_set_id":"r"`, `"rule_set_id":"spare"`, 1),
		"remote":    strings.Replace(lib, `"id":"extra"`, `"id":"extra","source":{"url":"https://example.invalid/SENSITIVE","fetchLineID":"free"}`, 1),
		"protected": strings.Replace(lib, `"vpn_server":"private.invalid"`, `"vpn_username":"SENSITIVE","vpn_server":"private.invalid"`, 1),
	} {
		c, err := projectLibrary(text)
		if err != nil {
			t.Fatal(mode, err)
		}
		if _, _, err = c.sourceRemoval(text); err == nil || strings.Contains(err.Error(), "SENSITIVE") {
			t.Fatal(mode, err)
		}
	}
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"save", "cancel", "stale", "conflict"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			keys := &windowsdesktop.MemoryKeys{}
			s, e := windowsdesktop.LoadOrCreate(dir, keys)
			if e != nil || s.Save(lib) != nil {
				t.Fatal("setup")
			}
			current := true
			expected := lib
			reviews := 0
			after, e := c.reviewSourceRemoval(s, func() bool { return current }, func(body string) bool {
				reviews++
				if !strings.Contains(body, "第 1 项") || !strings.Contains(body, "1 条线路和 1 个规则集") || strings.Contains(body, "private.invalid") {
					t.Fatal(body)
				}
				if mode == "stale" {
					current = false
				}
				if mode == "conflict" {
					other, err := windowsdesktop.Load(dir, keys)
					expected = editFixture
					if err != nil || other.Save(expected) != nil {
						t.Fatal("concurrent edit")
					}
				}
				return mode != "cancel"
			})
			if reviews != 1 || (mode == "stale" || mode == "conflict") != errors.Is(e, errChanged) {
				t.Fatal(e, reviews)
			}
			reopened, err := windowsdesktop.Load(dir, keys)
			if err != nil {
				t.Fatal(err)
			}
			got, err := reopened.Text()
			if err != nil {
				t.Fatal(err)
			}
			if mode == "save" {
				if e != nil || after.editorID != "local" || len(after.sources) != 1 || after.active != c.active || after.automatic != c.automatic || after.checkSnapshot(got) != nil || strings.Contains(got, "private.invalid") {
					t.Fatal("wrong removal", e)
				}
				editTestPreserved(t, got)
			} else if got != expected {
				t.Fatal("overwritten")
			}
		})
	}
}
