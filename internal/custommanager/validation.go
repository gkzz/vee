package custommanager

import (
	"fmt"
	"regexp"
)

// Compile validates in input order. Never expose pattern text in diagnostics.
func Compile(rules []Rule) ([]Manager, error) {
	names := make(map[string]bool, len(rules))
	var managers []Manager
	for i, rule := range rules {
		if rule.Name == "" || names[rule.Name] {
			return nil, fmt.Errorf("customManagers[%d].name must be nonempty and unique", i)
		}
		names[rule.Name] = true
		if rule.CustomType != Regex {
			return nil, fmt.Errorf("customManagers[%d].customType must be %q", i, Regex)
		}
		match, err := CompileFileMatcher(rule.FilePattern)
		if err != nil {
			return nil, fmt.Errorf("customManagers[%d].filePattern %w", i, err)
		}
		pattern, err := compileMatchPattern(rule.MatchPattern)
		if err != nil {
			return nil, fmt.Errorf("customManagers[%d].matchPattern %w", i, err)
		}
		managers = append(managers, Manager{rule.Name, match, pattern, pattern.SubexpIndex("version")})
	}
	return managers, nil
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
