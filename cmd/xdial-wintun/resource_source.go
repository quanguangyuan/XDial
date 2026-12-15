package main

import "fmt"

func (c catalog) localSourceField() (formField, []memberChoice) {
	f := formField{Label: "保存并设为编辑来源（仅本地）"}
	var rows []memberChoice
	for i, s := range c.sources {
		if s.Remote || s.ID == "" {
			continue
		}
		if s.ID == c.editorID {
			f.Selected = len(rows)
		}
		label := fmt.Sprintf("第 %d 项 · %s", i+1, s.Name)
		f.Choices = append(f.Choices, label)
		rows = append(rows, memberChoice{s.ID, label, i + 1})
	}
	return f, rows
}
