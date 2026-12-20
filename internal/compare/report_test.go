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
