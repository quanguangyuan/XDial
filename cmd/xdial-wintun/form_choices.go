package main

import (
	"fmt"
	"slices"
	"strings"
)

type formField struct {
	Secret    bool
	Cue       string
	Toggle    bool // Two choices, with index zero meaning on.
	Label     string
	Value     string
	Choices   []string
	Selected  int
	ReadOnly  bool
	Multiline bool
	// A search field filters the following dropdown, never the stored value.
	FilterNext bool
	visible    []int
	// Full catalog positions. Zero denotes an unnumbered action.
	ordinals []int
}

func outletFields(first formField, label string, rows []memberChoice, current string, initial bool) []formField {
	field := formField{Label: label, Selected: -1}
	for i, r := range rows {
		field.ordinals = append(field.ordinals, r.ordinal)
		field.Choices = append(field.Choices, fmt.Sprintf("%d. %s", r.ordinal, r.label))
		if r.id == current {
			field.Selected = i
		}
	}
	if initial && field.Selected < 0 && len(rows) > 0 {
		field.Selected = 0
	}
	return []formField{first, {Label: "搜索线路（F3 编号如 #3、名称、协议或来源）", FilterNext: true}, field}
}

// Retain the original index while its choice is hidden. Filtering alone must
// never move a scene binding or switch an outlet to the first visible row.
func (f *formField) filterChoices(query string) int {
	f.visible = f.visible[:0]
	words := strings.Fields(strings.ToLower(query))
	var wanted map[int]bool
	if f.ordinals != nil {
		if len(f.ordinals) != len(f.Choices) {
			return -1
		}
		wanted, words = numberedQuery(words)
	}
	selected := -1
	for n, label := range f.Choices {
		if wanted != nil && !wanted[f.ordinals[n]] || !matchesMember(label, words) {
			continue
		}
		if n == f.Selected {
			selected = len(f.visible)
		}
		f.visible = append(f.visible, n)
	}
	return selected
}

func (f *formField) selectVisible(index int) bool {
	if index < 0 || index >= len(f.visible) {
		return false
	}
	f.Selected = f.visible[index]
	return true
}

func filteredChoicesReady(fields []formField) bool {
	for i, f := range fields {
		if f.FilterNext && (i+1 == len(fields) || !slices.Contains(fields[i+1].visible, fields[i+1].Selected)) {
			return false
		}
	}
	return true
}
