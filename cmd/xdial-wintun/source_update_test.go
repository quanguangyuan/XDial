package main

import (
	"github.com/kafeifei/xdial/core/config"
	"github.com/kafeifei/xdial/core/windowsdesktop"
	"strings"
	"testing"
)

func TestLocalImportUpdate(t *testing.T) {
	lib, e := sampleLibrary()
	if e != nil {
		t.Fatal(e)
	}
	doc := `{"lines":[{"id":"v","name":"First","enabled":true,"type":"vpn","vpn_server":"lab.invalid"}],"scenarios":[{"id":"work","name":"Lab","default_line_id":"v"}],"active_scenario_id":"work"}`
	preview, _, e := previewLocal(lib, "Lab", []byte(doc))
	if e != nil {
		t.Fatal(e)
	}
	imported, e := config.CommitProfileLibraryPreview(lib, preview)
	if e != nil {
		t.Fatal(e)
	}
	incoming := []byte(strings.Replace(doc, "First", "Second", 1))
	for _, mode := range []string{"save", "renamed", "cancel", "stale", "local", "remote", "base"} {
		t.Run(mode, func(t *testing.T) {
			text := imported
			name := "Lab"
			switch mode {
			case "renamed":
				src, err := projectLibrary(text)
				if err != nil {
					t.Fatal(err)
				}
				name = "New label"
				text = editTestApply(t, text, catalogEdit{op: "renameSource", id: src.editorID, index: len(src.sources) - 1, name: name})
			case "local":
				text = strings.Replace(text, `"name":"First"`, `"name":"Edited"`, 1)
			case "base":
				text = lib
			case "remote":
				text = strings.Replace(editFixture, `"profiles":[`, `"profiles":[`+editRemote+",", 1)
				text = editTestApply(t, text, catalogEdit{op: "selectSource", id: "remote"})
			}
			c, err := projectLibrary(text)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			keys := &windowsdesktop.MemoryKeys{}
			s, err := windowsdesktop.LoadOrCreate(dir, keys)
			if err != nil || s.Save(text) != nil {
				t.Fatal("setup")
			}
			reviews := 0
			current := true
			after, err := c.reviewSource(s, "ignored", incoming, true, func() bool { return current }, func(body string) bool {
				reviews++
				if !strings.Contains(body, "更新当前本地来源 · "+name) || !strings.Contains(body, "修改 1") || strings.Contains(body, ".invalid") {
					t.Fatal(body)
				}
				if mode == "stale" {
					current = false
				}
				return mode != "cancel"
			})
			reopened, e := windowsdesktop.Load(dir, keys)
			if e != nil {
				t.Fatal(e)
			}
			got, e := reopened.Text()
			if e != nil {
				t.Fatal(e)
			}
			if mode == "save" || mode == "renamed" {
				if err != nil || reviews != 1 || after.editor != name || after.editorID != c.editorID || after.active != c.active || after.automatic != c.automatic || !strings.Contains(got, "Second") || after.checkSnapshot(got) != nil {
					t.Fatal("save", err, reviews)
				}
				return
			}
			blocked := mode == "local" || mode == "remote" || mode == "base"
			if (mode != "cancel") != (err != nil) || blocked != (reviews == 0) || got != text {
				t.Fatal("unexpected save", err, reviews)
			}
		})
	}
}
