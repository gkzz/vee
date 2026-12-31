// Package custommanager validates custom managers without scanning files.
// See docs/specs/internal/custommanager/README.md.
package custommanager

import (
	"fmt"
	"regexp"
)

// Regex is the default and only supported custom manager type.
const Regex = "regex"

// Rule holds the decoded fields of one custom manager after applying defaults.
type Rule struct {
	Name, CustomType, FilePattern, MatchPattern string
}

// Validate checks custom managers in input order. Compiler errors can contain private
// patterns, so diagnostics identify the field without quoting its value.
func Validate(rules []Rule) error {
	names := make(map[string]bool, len(rules))
	for i, rule := range rules {
		if rule.Name == "" || names[rule.Name] {
			return fmt.Errorf("customManagers[%d].name must be nonempty and unique", i)
		}
		names[rule.Name] = true
		if rule.CustomType != Regex {
			return fmt.Errorf("customManagers[%d].customType must be %q", i, Regex)
		}
		if _, err := CompileFileMatcher(rule.FilePattern); err != nil {
			return fmt.Errorf("customManagers[%d].filePattern %w", i, err)
		}
		pattern, err := regexp.Compile(rule.MatchPattern)
		if err != nil {
			return fmt.Errorf("customManagers[%d].matchPattern is not a valid Go regular expression", i)
		}
		count := 0
		for _, name := range pattern.SubexpNames() {
			if name == "version" {
				count++
			}
		}
		if count != 1 {
			return fmt.Errorf("customManagers[%d].matchPattern must have exactly one named version group", i)
		}
	}
	return nil
}

// CompileFileMatcher builds a whole-path predicate for repository-relative Git paths.
func CompileFileMatcher(pattern string) (func(string) bool, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("is not a valid Go regular expression")
	}
	// A shorter alternative can match a prefix before a full match.
	re.Longest()
	return func(path string) bool {
		loc := re.FindStringIndex(path)
		return loc != nil && loc[0] == 0 && loc[1] == len(path)
	}, nil
}
