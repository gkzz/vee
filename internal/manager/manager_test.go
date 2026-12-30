package manager

import (
	"slices"
	"testing"
)

func TestIndependentChecks(t *testing.T) {
	const name = ".github/workflows/ci.yml"
	settings := Settings{GitHubActions: true}
	workflow := NewChecks(settings)
	settings = Settings{Dockerfile: true}
	image := NewChecks(settings)
	if !workflow.Select(name).Direct() || workflow.Select("Dockerfile").Direct() ||
		!image.Select("Dockerfile").Direct() || image.Select(name).Direct() ||
		NewChecks(Settings{}).Select(name).Direct() {
		t.Fatal("check selection leaked across comparisons")
	}
	changes, gaps := workflow.Select(name).Evaluate(name, nil, []byte("jobs:\n  build:\n    steps:\n      - uses: actions/checkout@v4\n"))
	want := Change{Manager: "github-actions", Kind: "step", JobID: "build", Module: "actions/checkout", After: "v4"}
	if !slices.Equal(changes, []Change{want}) || len(gaps) != 0 {
		t.Fatalf("workflow changes %+v, gaps %+v", changes, gaps)
	}
}

func TestOverlappingChecks(t *testing.T) {
	const name = ".github/workflows/Dockerfile.yml"
	checks := NewChecks(Settings{GitHubActions: true, Dockerfile: true})
	reversed := NewChecks(Settings{GitHubActions: true, Dockerfile: true})
	slices.Reverse(reversed.list)
	for _, set := range []Checks{checks, reversed} {
		selected := set.Select(name)
		changes, gaps := selected.Evaluate(name, []byte("FROM node:22 AS build\n"), []byte("FROM node:24 AS build\n"))
		want := Change{Manager: "dockerfile", Kind: "base-image", Stage: "build", Before: "node:22", After: "node:24"}
		if !slices.Equal(changes, []Change{want}) {
			t.Fatalf("image changes %+v", changes)
		}
		if len(gaps) != 1 || gaps[0].Manager != "github-actions" || gaps[0].Kind != "step" || gaps[0].Code != "workflowUnreadable" {
			t.Fatalf("workflow gaps %+v", gaps)
		}
	}
}

func TestSupportingInputDoesNotRunCheck(t *testing.T) {
	set := Checks{list: []check{{selectPath: func(string) role { return support }}}}
	selected := set.Select("support")
	if !selected.Supporting() || selected.Direct() {
		t.Fatalf("unexpected selection %+v", selected)
	}
	changes, gaps := selected.Evaluate("support", nil, nil)
	if len(changes)+len(gaps) != 0 {
		t.Fatal("supporting file produced standalone results")
	}
}

func TestDiagnosticOrder(t *testing.T) {
	const name = ".github/workflows/Dockerfile.yml"
	set := NewChecks(Settings{GitHubActions: true, Dockerfile: true})
	evaluate := func() []Issue {
		_, gaps := set.Select(name).Evaluate(name, nil, []byte("FROM ${BASE} AS build\n"))
		return gaps
	}
	first := evaluate()
	slices.Reverse(set.list)
	second := evaluate()
	if len(first) != 2 || first[0].Manager != "dockerfile" || first[1].Manager != "github-actions" || !slices.Equal(first, second) {
		t.Fatalf("diagnostics in both registration orders: %+v and %+v", first, second)
	}
}
