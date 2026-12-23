package compare

import (
	"testing"

	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/report"
)

func TestBuildKeepsConfirmedChangesWithDiagnostics(t *testing.T) {
	got := Build(diff.Result{
		Requirements: []diff.RequirementChange{{
			Path: "package.json", Module: "typescript",
			AfterType: "dependencies", After: "5.9.0",
		}},
		ComparisonIssues: map[string][]diff.ComparisonIssue{
			"mise.toml": {{Code: "nonRegularManifest", Message: "not a regular file"}},
		},
	})
	if got.Complete || len(got.Diagnostics) != 1 || len(got.Changes) != 1 {
		t.Fatalf("expected incomplete report with one change and one diagnostic: %+v", got)
	}
	want := report.Diagnostic{PackageFile: "mise.toml", Code: "nonRegularManifest", Message: "not a regular file"}
	if got.Diagnostics[0] != want {
		t.Errorf("diagnostic = %+v, want %+v", got.Diagnostics[0], want)
	}
	change := got.Changes[0]
	if change.DepName != "typescript" || change.ChangeType != report.ChangeAdded || change.VersionChange != nil {
		t.Errorf("expected confirmed addition: %+v", change)
	}
}

func TestBuildTypeChangeWithEmptyVersion(t *testing.T) {
	got := Build(diff.Result{Requirements: []diff.RequirementChange{{
		Path: "package.json", Module: "widget",
		BeforeType: "devDependencies", AfterType: "dependencies",
	}}})
	if !got.Complete || len(got.Changes) != 1 {
		t.Fatalf("expected one confirmed change: %+v", got)
	}
	c := got.Changes[0]
	if c.Before == nil || c.Before.DepType != "devDependencies" || c.After == nil || c.After.DepType != "dependencies" {
		t.Fatalf("empty versions must preserve both declarations: %+v", c)
	}
	if c.ChangeType != report.ChangeModified || c.VersionChange == nil || *c.VersionChange != report.VersionUnchanged {
		t.Errorf("expected a type change with unchanged version: %+v", c)
	}
}

func TestBuildOrdersMiseMinimumBeforeSameNamedTool(t *testing.T) {
	got := Build(diff.Result{Requirements: []diff.RequirementChange{
		{Path: "mise.toml", Module: "mise", AfterType: "tools", After: "latest"},
		{Path: "mise.toml", Module: "mise", BeforeType: "minimum", Before: "1.0.0"},
	}})
	if len(got.Changes) != 2 || got.Changes[0].DisplayType() != "minimum" || got.Changes[1].DisplayType() != "tools" {
		t.Fatalf("unexpected order: %+v", got.Changes)
	}
}

func TestBuildExpandedMise(t *testing.T) {
	empty := Build(diff.Result{MisePairs: []diff.LockComparison{}})
	if empty.SchemaVersion != 3 || empty.MisePairs == nil || empty.MiseLock != nil {
		t.Fatalf("empty expanded report: %+v", empty)
	}
	r := Build(diff.Result{MisePairs: []diff.LockComparison{{
		LockPath: "mise.lock", ConfigPaths: []string{".mise.toml"}, Status: "available",
		Updates: []diff.ToolUpdate{{
			Name: "node", RequestedBefore: "22", RequestedAfter: "23", LockedBefore: "22.1", LockedAfter: "23.1",
		}},
	}}})
	json, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := report.ReadJSON([]byte(json))
	if err != nil || len(saved.MisePairs) != 1 || len(saved.MisePairs[0].Updates) != 1 {
		t.Fatal(json, err)
	}
	want := report.PairUpdate{Name: "node", Requested: report.PairVersions{Before: "22", After: "23", Changed: true}, Locked: report.PairVersions{Before: "22.1", After: "23.1", Changed: true}}
	if got := saved.MisePairs[0].Updates[0]; got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
