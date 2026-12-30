package diff

import "testing"

func TestPathSelection(t *testing.T) {
	enabled := Options{GitHubActions: true, Dockerfile: true, MiseLockExpanded: true, MiseLockDirs: []string{"app"}}
	for _, tc := range []struct {
		path string
		opts Options
		want pathChecks
	}{
		{"app/go.mod", Options{}, pathChecks{manifest: true}},
		{"app/package.json", Options{}, pathChecks{manifest: true}},
		{"app/.mise.toml", Options{}, pathChecks{manifest: true}},
		{".config/mise/config.toml", Options{}, pathChecks{manifest: true}},
		{"app/go.work", Options{}, pathChecks{support: true}},
		{"go.sum", enabled, pathChecks{}},
		{"app/mise.lock", Options{MiseLock: true}, pathChecks{}},
		{MiseLockPath, Options{MiseLock: true}, pathChecks{support: true}},
		{"app/mise.lock", enabled, pathChecks{support: true}},
		{"other/mise.lock", enabled, pathChecks{}},
		{".github/workflows/Dockerfile.yml", Options{}, pathChecks{}},
		{".github/workflows/Dockerfile.yml", enabled, pathChecks{workflow: true, dockerfile: true}},
		{".github/workflows/test.yml", enabled, pathChecks{workflow: true}},
		{"app/Dockerfile", enabled, pathChecks{dockerfile: true}},
		{"app/Dockerfile.dockerignore", enabled, pathChecks{}},
	} {
		if got := tc.opts.checksFor(tc.path); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.path, got, tc.want)
		}
		if got := tc.opts.NeedsSnapshotPath(tc.path); got != (tc.want != pathChecks{}) {
			t.Errorf("%s: unexpected snapshot selection %t", tc.path, got)
		}
	}
}

func TestOverlappingReferenceChecks(t *testing.T) {
	const name = ".github/workflows/Dockerfile.yml"
	opts := Options{GitHubActions: true, Dockerfile: true}
	before := Inventory{name: {ID: "old", Regular: true}}
	after := Inventory{name: {ID: "new", Regular: true}}
	got, err := opts.Compare(before, after, []string{name}, func(id string) (string, error) {
		return "FROM node:" + id + "\n", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Requirements) != 1 || got.Requirements[0].AfterType != "base-image" {
		t.Errorf("expected the Dockerfile change, got %+v", got.Requirements)
	}
	if gaps := got.ComparisonIssues[name]; len(gaps) != 1 || gaps[0].Code != "workflowUnreadable" {
		t.Errorf("expected the workflow diagnostic, got %+v", gaps)
	}
}
