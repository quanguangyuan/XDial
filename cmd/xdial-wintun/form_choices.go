package main

import (
	"slices"
	"strings"
)

type formField struct {
	Label     string
	Value     string
	Choices   []string
	Selected  int
	ReadOnly  bool
	Multiline bool
	// A search field filters the following dropdown, never the stored value.
	FilterNext bool
	visible    []int
}

// Retain the original index while its choice is hidden. Filtering alone must
// never move a scene binding or switch an outlet to the first visible row.
func (f *formField) filterChoices(query string) int {
	f.visible = f.visible[:0]
	words := strings.Fields(strings.ToLower(query))
	selected := -1
	for n, label := range f.Choices {
		if !matchesMember(label, words) {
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
