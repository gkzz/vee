// Package custommanager validates custom managers and counts captured versions.
// See docs/specs/internal/custommanager/README.md.
package custommanager

import "regexp"

// Regex is the default and only supported custom manager type.
const Regex = "regex"

// Rule holds the decoded fields of one custom manager after applying defaults.
type Rule struct {
	Name, CustomType, FilePattern, MatchPattern string
}

// Manager reuses the same compiled patterns for both snapshots.
type Manager struct {
	Name    string
	Matches func(string) bool
	pattern *regexp.Regexp
	version int
}
