package github

import (
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

func TestDependencySummary(t *testing.T) {
	const update = "golang.org/x/mod v0.43.0 → v0.44.0"
	for _, failed := range []bool{true, false} {
		got, err := DependencySummary(strings.NewReader(update+"\r# heading"), failed, nil, "")
		if err != nil || !strings.Contains(got, "    "+update+"\n    # heading") || strings.Contains(got, "diagnostics") != failed {
			t.Fatalf("summary %q, error %v", got, err)
		}
	}
	got, err := DependencySummary(strings.NewReader(""), true, nil, "")
	if err != nil || !strings.Contains(got, "No report") {
		t.Fatal(got, err)
	}
}

func TestPnpmSummary(t *testing.T) {
	if got := PnpmSummary("private", true); strings.Contains(got, "private") || !strings.Contains(got, "Check the Git diff") {
		t.Fatal(got)
	}
	if got := PnpmSummary("- No changes.", false); !strings.Contains(got, "vee-pnpm-research") || !strings.Contains(got, "- No changes.") {
		t.Fatal(got)
	}
}

func TestEmptyReviewScope(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
		want string
	}{
		{"complete", `{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[]}`, "No changes detected in the enabled checks"},
		{"incomplete", `{"schemaVersion":1,"complete":false,"changes":[],"diagnostics":[{"code":"gap","message":"private","packageFile":"go.mod"}]}`, "No changes confirmed"},
		{"unavailable", `{"schemaVersion":2,"complete":true,"changes":[],"diagnostics":[],"miseLock":{"path":".config/mise/mise.lock","status":"unavailable","updates":[]}}`, "Lock data was unavailable"},
		{"selected", `{"schemaVersion":4,"complete":true,"changes":[],"diagnostics":[],"miseLockDirs":["apps/web"],"misePairs":[]}`, "selected directories"},
		{"expanded", `{"schemaVersion":3,"complete":true,"changes":[],"diagnostics":[],"misePairs":[]}`, "Nested lockfiles"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := report.ReadJSON([]byte(tc.data))
			if err != nil {
				t.Fatal(err)
			}
			got, err := DependencySummary(strings.NewReader(r.Text()), !r.Complete, &r, "")
			if err != nil || !strings.Contains(got, tc.want) || strings.Contains(got, "private") {
				t.Fatalf("summary %q, error %v", got, err)
			}
			if !r.Complete && strings.Contains(got, "enabled checks") {
				t.Fatal("incomplete review described as complete")
			}
		})
	}
}

func TestGroupedUpdatesAreNotEmpty(t *testing.T) {
	for _, r := range []report.Report{
		{Complete: true, MiseLock: &report.MiseLock{Updates: []report.ToolUpdate{{Name: "node"}}}},
		{Complete: true, MisePairs: []report.MisePair{{Updates: []report.PairUpdate{{Name: "node"}}}}},
	} {
		got, err := DependencySummary(strings.NewReader("1 tool update\n"), false, &r, "")
		if err != nil || strings.Contains(got, "No changes") {
			t.Fatalf("summary %q, error %v", got, err)
		}
	}
}

func TestEmptyReviewOmitsUnknownMinimumSetting(t *testing.T) {
	for _, setting := range []string{"", "yes"} {
		got := emptyReviewNote(&report.Report{SchemaVersion: 1, Complete: true}, false, setting)
		if !strings.Contains(got, "enabled checks") || strings.Contains(got, "minimum version") {
			t.Errorf("setting %q: %s", setting, got)
		}
	}
}
