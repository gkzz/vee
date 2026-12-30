package diff

import "testing"

func TestPlanSnapshotSelection(t *testing.T) {
	plan := Prepare(Options{GitHubActions: true, Dockerfile: true, MiseLockExpanded: true, MiseLockDirs: []string{"app"}})
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"app/go.mod", true},
		{"app/package.json", true},
		{"app/.mise.toml", true},
		{".config/mise/config.toml", true},
		{"app/go.work", true},
		{".config/mise/mise.lock", true},
		{"app/mise.lock", true},
		{"other/mise.lock", false},
		{".github/workflows/Dockerfile.yml", true},
		{"app/Dockerfile", true},
		{"go.sum", false},
		{"app/Dockerfile.dockerignore", false},
	} {
		if got := plan.NeedsSnapshotPath(tc.path); got != tc.want {
			t.Errorf("NeedsSnapshotPath(%q) = %t, want %t", tc.path, got, tc.want)
		}
	}
}

func TestPlanRunsOverlappingChecksOnSharedBlobs(t *testing.T) {
	const name = ".github/workflows/Dockerfile.yml"
	plan := Prepare(Options{GitHubActions: true, Dockerfile: true})
	reads := map[string]int{}
	before := Inventory{name: {ID: "before", Regular: true}}
	after := Inventory{name: {ID: "after", Regular: true}}
	got, err := plan.Compare(before, after, []string{name}, func(id string) (string, error) {
		reads[id]++
		if id == "before" {
			return "FROM node:22 AS build\n", nil
		}
		return "FROM node:24 AS build\n", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if reads["before"] != 1 || reads["after"] != 1 {
		t.Fatalf("overlapping checks should share captured bytes, reads = %+v", reads)
	}
	want := RequirementChange{Path: name, Stage: "build", BeforeType: "base-image", AfterType: "base-image", Before: "node:22", After: "node:24"}
	if len(got.Requirements) != 1 || got.Requirements[0] != want {
		t.Fatalf("Dockerfile result %+v, want %+v", got.Requirements, want)
	}
	issues := got.ComparisonIssues[name]
	if len(issues) != 1 || issues[0].Code != "workflowUnreadable" {
		t.Fatalf("workflow diagnostic %+v", issues)
	}
}

func TestPlanOptionalPaths(t *testing.T) {
	for _, tc := range []struct {
		options Options
		path    string
		want    bool
	}{
		{Options{}, ".github/workflows/Dockerfile.yml", false},
		{Options{GitHubActions: true}, ".github/workflows/ci.yml", true},
		{Options{Dockerfile: true}, ".github/workflows/ci.yml", false},
		{Options{GitHubActions: true}, "Dockerfile", false},
		{Options{MiseLock: true}, MiseLockPath, true},
		{Options{MiseLock: true}, "app/mise.lock", false},
	} {
		if got := Prepare(tc.options).NeedsSnapshotPath(tc.path); got != tc.want {
			t.Errorf("NeedsSnapshotPath(%q) = %t, want %t", tc.path, got, tc.want)
		}
	}
}

func TestPlanOwnsMiseLockDirs(t *testing.T) {
	dirs := []string{"app"}
	plan := Prepare(Options{MiseLockExpanded: true, MiseLockDirs: dirs})
	dirs[0] = "other"
	if !plan.NeedsSnapshotPath("app/mise.lock") || plan.NeedsSnapshotPath("other/mise.lock") {
		t.Error("mutating the input changed the plan")
	}

	result, err := plan.Compare(nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.MiseLockDirs) != 1 || result.MiseLockDirs[0] != "app" {
		t.Fatalf("unexpected selection: %v", result.MiseLockDirs)
	}
	result.MiseLockDirs[0] = "third"
	if !plan.NeedsSnapshotPath("app/mise.lock") || plan.NeedsSnapshotPath("third/mise.lock") {
		t.Error("mutating the result changed the plan")
	}
}
