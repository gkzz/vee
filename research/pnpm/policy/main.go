// Command policy compares local Renovate rules on a fixed list of dependencies.
// rules.mjs validates JSON5 and supplies the ordered direct dependencies.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

type object = map[string]any
type dependency struct {
	Name    string `json:"name"`
	Section string `json:"section"`
}
type configuration struct {
	Keys  []string
	Rules []object
}
type input struct {
	Deps          []dependency
	Before, After configuration
}
type report struct {
	Rows []row    `json:"rows"`
	Gaps []string `json:"gaps"`
}
type row struct {
	dependency
	Type          string   `json:"type"`
	Before        object   `json:"before"`
	After         object   `json:"after"`
	Changed       []string `json:"changed"`
	LocalChanged  []string `json:"localChanged"`
	Indeterminate []string `json:"indeterminate"`
}

var fields = []string{"automerge", "dependencyDashboardApproval", "groupName"}
var pattern = regexp.MustCompile(`^(@[\w.-]+/)?[\w.-]+$`)

func configGaps(config configuration) []string {
	var reasons []string
	for _, key := range config.Keys {
		switch key {
		case "$schema", "packageRules", "description":
		case "extends":
			reasons = append(reasons, "unresolved presets")
		default:
			reasons = append(reasons, "unsupported option: "+key)
		}
	}
	return reasons
}

// A known mismatch excludes a rule even if another condition is unsupported.
func matches(rule object, values map[string]string) (applies, supported bool) {
	found := false
	supported = true
	for k, v := range rule {
		if slices.Contains(fields, k) || k == "description" {
			continue
		}
		want, known := values[k]
		list, ok := v.([]any)
		if !known || !ok || len(list) == 0 {
			supported = false
			continue
		}
		found = true
		valid, hit := true, false
		for _, item := range list {
			s, ok := item.(string)
			if !ok || !pattern.MatchString(s) {
				valid = false
				break
			}
			if k == "matchPackageNames" || k == "matchDepTypes" {
				want = strings.ToLower(want)
				s = strings.ToLower(s)
			}
			hit = hit || s == want
		}
		if !valid {
			supported = false
		} else if !hit {
			return false, false
		}
	}
	return true, found && supported
}

func settings(config configuration, global []string, values map[string]string) (object, []string) {
	reasons := slices.Clone(global)
	local := object{}
	for i, rule := range config.Rules {
		applies, supported := matches(rule, values)
		if !applies {
			continue
		}
		if !supported {
			reasons = append(reasons, fmt.Sprintf("unsupported conditions in rule %d", i))
			continue
		}
		for _, key := range fields {
			value, present := rule[key]
			if !present {
				continue
			}
			_, valid := value.(bool)
			if key == "groupName" {
				_, str := value.(string)
				valid = str || value == nil
			}
			if valid {
				local[key] = value
			} else {
				reasons = append(reasons, fmt.Sprintf("invalid %s in rule %d", key, i))
			}
		}
	}
	return local, reasons
}

func effective(local object, reasons []string) object {
	result := object{"local": local}
	for _, key := range fields {
		value, present := local[key]
		switch {
		case len(reasons) > 0:
			result[key] = object{"unknown": reasons}
		case !present:
			result[key] = object{"unknown": []string{"no explicit setting"}}
		default:
			result[key] = value
		}
	}
	return result
}

func evaluate(in input) report {
	out := report{Rows: []row{}, Gaps: []string{}}
	seen := map[string]bool{}
	record := func(prefix string, reasons []string) {
		for _, reason := range reasons {
			gap := prefix + reason
			if !seen[gap] {
				seen[gap] = true
				out.Gaps = append(out.Gaps, gap)
			}
		}
	}
	left, right := configGaps(in.Before), configGaps(in.After)
	record("before: ", left)
	record("after: ", right)
	for _, dep := range in.Deps {
		for _, kind := range []string{"major", "minor", "patch"} {
			values := map[string]string{"matchManagers": "npm", "matchPackageNames": dep.Name, "matchDepTypes": dep.Section, "matchUpdateTypes": kind}
			a, ag := settings(in.Before, left, values)
			b, bg := settings(in.After, right, values)
			record("before: ", ag)
			record("after: ", bg)
			r := row{dependency: dep, Type: kind, Before: effective(a, ag), After: effective(b, bg),
				Changed: []string{}, LocalChanged: []string{}, Indeterminate: []string{}}
			for _, key := range fields {
				x, hasX := a[key]
				y, hasY := b[key]
				if hasX != hasY || x != y {
					r.LocalChanged = append(r.LocalChanged, key)
				}
				if !hasX || !hasY || len(ag)+len(bg) > 0 {
					r.Indeterminate = append(r.Indeterminate, key)
				} else if x != y {
					r.Changed = append(r.Changed, key)
				}
			}
			out.Rows = append(out.Rows, r)
		}
	}
	return out
}

func main() {
	var in input
	if json.NewDecoder(os.Stdin).Decode(&in) != nil || json.NewEncoder(os.Stdout).Encode(evaluate(in)) != nil {
		os.Exit(1)
	}
}
