package main

import "fmt"

const mappingPageSize = 12

// A reference is a saved F6 ordinal, never a rule ID or a filtered index.
func mappingOffset(rows []memberChoice, ordinal int) int {
	if ordinal > 0 {
		for i, row := range rows {
			if row.ordinal == ordinal {
				return i - i%mappingPageSize
			}
		}
	}
	return -1
}

// Page only the display. Keep the whole result available for batch actions.
type mappingPage struct {
	rows    []memberChoice
	nav     []menuItem
	offsets []int
}

func newMappingPage(rows []memberChoice, offset, reference, source int) mappingPage {
	// Deselecting the final item in selected-only mode can remove a page.
	if offset >= len(rows) {
		offset = max(0, (len(rows)-1)/mappingPageSize*mappingPageSize)
	}
	p := mappingPage{rows: rows[offset:min(offset+mappingPageSize, len(rows))]}
	if len(rows) <= mappingPageSize {
		return p
	}
	add := func(label string, to int) {
		p.nav = append(p.nav, menuItem{title: label, disabled: to < 0 || to >= len(rows) || to == offset})
		p.offsets = append(p.offsets, to)
	}
	add("上一页", offset-mappingPageSize)
	add(fmt.Sprintf("下一页（当前 %d/%d）", offset/mappingPageSize+1, (len(rows)-1)/mappingPageSize+1), offset+mappingPageSize)
	jump := func(label string, ordinal int) {
		if ordinal <= 0 {
			return
		}
		to := mappingOffset(rows, ordinal)
		if to < 0 {
			label += "（不在筛选结果中）"
		}
		add(fmt.Sprintf("定位%s · F6 #%d", label, ordinal), to)
	}
	jump("原引用", reference)
	if source != reference {
		jump("单目标来源", source)
	}
	return p
}
