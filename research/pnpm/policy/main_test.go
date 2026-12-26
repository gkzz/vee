package main

import (
	"reflect"
	"testing"
)

func rule(name string, values object) object {
	out := object{
		"matchManagers":     []any{"npm"},
		"matchPackageNames": []any{name},
		"matchDepTypes":     []any{"dependencies"},
		"matchUpdateTypes":  []any{"major"},
	}
	for key, value := range values {
		out[key] = value
	}
	return out
}

func config(rules ...object) configuration {
	return configuration{Keys: []string{"packageRules"}, Rules: rules}
}

func TestEvaluateReportsConfigGapsWithoutDependencies(t *testing.T) {
	got := evaluate(input{
		Deps:   nil,
		Before: configuration{Keys: []string{"enabled"}},
		After:  configuration{Keys: []string{"extends"}},
	})
	if len(got.Rows) != 0 {
		t.Fatalf("rows = %d, want none", len(got.Rows))
	}
	want := []string{"before: unsupported option: enabled", "after: unresolved presets"}
	if !reflect.DeepEqual(got.Gaps, want) {
		t.Fatalf("gaps = %#v, want %#v", got.Gaps, want)
	}
}

func TestEvaluateUsesLaterMatchingRule(t *testing.T) {
	got := evaluate(input{
		Deps: []dependency{{Name: "tool", Section: "dependencies"}},
		Before: config(
			rule("tool", object{"automerge": false}),
			rule("tool", object{"automerge": true}),
		),
		After: config(
			rule("tool", object{"automerge": false}),
			rule("tool", object{"automerge": false}),
		),
	})
	if len(got.Rows) != 3 {
		t.Fatalf("rows = %d, want major, minor, and patch", len(got.Rows))
	}
	row := got.Rows[0]
	if !reflect.DeepEqual(row.Changed, []string{"automerge"}) {
		t.Fatalf("changed = %#v, want automerge", row.Changed)
	}
	if !reflect.DeepEqual(row.LocalChanged, []string{"automerge"}) {
		t.Fatalf("localChanged = %#v, want automerge", row.LocalChanged)
	}
}

func TestEvaluateDistinguishesNilGroupNameFromAbsent(t *testing.T) {
	got := evaluate(input{
		Deps:   []dependency{{Name: "tool", Section: "dependencies"}},
		Before: config(rule("tool", object{"groupName": nil})),
		After:  config(rule("tool", object{})),
	})
	row := got.Rows[0]
	if !reflect.DeepEqual(row.LocalChanged, []string{"groupName"}) {
		t.Fatalf("localChanged = %#v, want groupName", row.LocalChanged)
	}
	if !reflect.DeepEqual(row.Indeterminate, []string{"automerge", "dependencyDashboardApproval", "groupName"}) {
		t.Fatalf("indeterminate = %#v", row.Indeterminate)
	}
}
