package diff

import (
	"fmt"
	"maps"
	"slices"

	"github.com/gkzz/vee/internal/custommanager"
)

// CustomChange preserves observed counts without pairing individual declarations.
type CustomChange struct {
	Path, Name    string
	Before, After map[string]int
}

func (result *Result) compareCustom(path string, managers []custommanager.Manager, before, after Inventory, read func(string) (string, error), fits func([]string) (bool, error)) error {
	var contents [2]string
	var present [2]bool
	var ids []string
	blocked := ""
	for i, files := range []Inventory{before, after} {
		entry, ok := files[path]
		if !ok {
			if obscuringPath(files, path) != "" {
				blocked = "cannot confirm file absence"
				break
			}
			continue
		}
		if !entry.Regular {
			blocked = "not a regular file"
			break
		}
		present[i] = true
		if !slices.Contains(ids, entry.ID) {
			ids = append(ids, entry.ID)
		}
	}
	if blocked == "" && fits != nil {
		ok, err := fits(ids)
		if err != nil {
			return err
		}
		if !ok {
			blocked = "input limit exceeded"
		}
	}
	if blocked == "" {
		for i, files := range []Inventory{before, after} {
			if !present[i] {
				continue
			}
			raw, err := read(files[path].ID)
			if err != nil {
				return err
			}
			contents[i] = raw
		}
	}
	for _, m := range managers {
		gap := func(reason string) {
			result.ComparisonIssues[path] = append(result.ComparisonIssues[path], ComparisonIssue{
				CustomName: m.Name, CustomReason: reason, Code: "customManagerIncomplete", Message: fmt.Sprintf("custom manager %q: %s", m.Name, reason),
			})
		}
		if blocked != "" {
			gap(blocked)
			continue
		}
		var counts [2]map[string]int
		var issues [2]error
		for i := range contents {
			if present[i] {
				counts[i], issues[i] = m.Extract(contents[i])
			}
		}
		if issues[0] == custommanager.ErrMatchLimit || issues[1] == custommanager.ErrMatchLimit {
			gap(custommanager.ErrMatchLimit.Error())
			continue
		}
		if issues[0] != nil || issues[1] != nil {
			gap(custommanager.ErrCapture.Error())
			continue
		}
		if present[0] && present[1] && occurrences(counts[0]) > occurrences(counts[1]) {
			gap("possible match loss")
		}
		if !maps.Equal(counts[0], counts[1]) {
			result.Custom = append(result.Custom, CustomChange{path, m.Name, counts[0], counts[1]})
		}
	}
	return nil
}

func occurrences(counts map[string]int) int {
	total := 0
	for _, n := range counts {
		total += n
	}
	return total
}

func cachedReader(read func(string) (string, error)) func(string) (string, error) {
	cache := make(map[string]string)
	return func(id string) (string, error) {
		if raw, ok := cache[id]; ok {
			return raw, nil
		}
		raw, err := read(id)
		if err == nil {
			cache[id] = raw
		}
		return raw, err
	}
}
