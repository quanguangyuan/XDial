package main

import "slices"

// Insert in original selection order before an unselected member. The end
// sentinel is explicit so a missing anchor never silently becomes an append.
func reorderMembers(all, ids []string, before string, index int) ([]string, bool) {
	if len(ids) == 0 || len(ids) >= len(all) {
		return nil, false
	}
	if before == "" {
		if index != -1 {
			return nil, false
		}
	} else if index < 0 || index >= len(all) || all[index] != before {
		return nil, false
	}
	seen := make(map[string]bool, len(all))
	out := make([]string, 0, len(all))
	n := 0
	for _, id := range all {
		if id == "" || seen[id] {
			return nil, false
		}
		seen[id] = true
		if n < len(ids) && id == ids[n] {
			if id == before {
				return nil, false
			}
			n++
			continue
		}
		if id == before {
			out = append(out, ids...)
		}
		out = append(out, id)
	}
	if n != len(ids) {
		return nil, false
	}
	if before == "" {
		out = append(out, ids...)
	}
	if slices.Equal(all, out) {
		return nil, false
	}
	return out, true
}
