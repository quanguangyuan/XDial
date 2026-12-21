package main

import (
	"fmt"
	"strings"
)

// Settings labels built from a page title or counts. The Mac uses the same
// lower-case nouns in its search prompts ("Search lines").
func searchHint(title string) string {
	return tr("搜索"+title, "Search "+strings.ToLower(uiText(title)))
}

func emptyListLabel(title string, none bool) string {
	if none {
		return tr("暂无"+title, "No "+strings.ToLower(uiText(title)))
	}
	return tr("没有匹配的"+title, "No matching "+strings.ToLower(uiText(title)))
}

func latencyProgress(done, total int) string {
	return tr(fmt.Sprintf("停止测速 · 已完成 %d/%d", done, total), fmt.Sprintf("Stop Testing · %d/%d done", done, total))
}
