package main

import (
	"errors"
	"fmt"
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

func TestCatalogSourceBlockers(t *testing.T) {
	extra := `{"id":"extra","name":"Local","profile":{"lines":[{"id":"unused","name":"Free","enabled":true,"type":"vpn","vpn_server":"private.invalid"}],"rule_sets":[{"id":"download","type":"url","fetch_line_id":"unused"},{"id":"spare","enabled":true,"type":"manual"}]}}`
	lib := strings.Replace(strings.Replace(editFixture, `"profiles":[`, `"profiles":[`+extra+",", 1), `"editingProfileID":"local"`, `"editingProfileID":"extra"`, 1)
	lib = strings.ReplaceAll(lib, `"default_line_id":"direct"`, `"default_line_id":"unused"`)
	lib = strings.Replace(lib, `"rule_set_id":"r"`, `"rule_set_id":"spare"`, 1)
	lib = strings.Replace(lib, `"id":"r","type":"manual"`, `"id":"r","type":"url","fetch_line_id":"unused","url":"https://test.invalid/SENSITIVE"`, 1)
	c, err := projectLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	next, body, err := c.sourceRemoval(lib)
	b, ok := err.(sourceBlockers)
	if !ok || len(b) != 2 || next != "" || body != "" {
		t.Fatal(err)
	}
	uses := b[0].lineUses
	if len(uses) != 3 || uses[0].owner != "a" || uses[1].owner != "b" || uses[2].kind != "" || !strings.Contains(uses[2].label, "规则 3") || strings.Contains(uses[2].label, "SENSITIVE") {
		t.Fatal(uses)
	}
	if b[1].ruleID != "spare" || b[1].title != "F8 #2 · 规则集 · 1 处引用" {
		t.Fatal(b)
	}
	for i, l := range c.lines {
		if l.id == "unused" && b[0].title != fmt.Sprintf("F3 #%d · 线路 · 3 处引用", i+1) {
			t.Fatal(b)
		}
	}
}
