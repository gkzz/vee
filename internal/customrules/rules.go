// Package customrules checks named version rules without scanning files.
// See docs/specs/internal/customrules/README.md.
package customrules

import (
	"fmt"
	"regexp"
)

// Rule holds the decoded fields of one custom manager.
type Rule struct {
	Name, FilePattern, MatchPattern string
}

// Validate checks rules in input order. Compiler errors can contain private
// patterns, so diagnostics identify the field without quoting its value.
func Validate(rules []Rule) error {
	names := make(map[string]bool, len(rules))
	for i, rule := range rules {
		if rule.Name == "" || names[rule.Name] {
			return fmt.Errorf("customManagers[%d].name must be nonempty and unique", i)
		}
		names[rule.Name] = true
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
