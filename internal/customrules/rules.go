// Package customrules validates custom managers without scanning files.
// See docs/specs/internal/customrules/README.md.
package customrules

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
		if _, err := regexp.Compile(rule.FilePattern); err != nil {
			return fmt.Errorf("customManagers[%d].filePattern is not a valid Go regular expression", i)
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
