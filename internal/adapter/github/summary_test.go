package github

import (
	"strings"
	"testing"
)

func TestDependencySummary(t *testing.T) {
	const update = "golang.org/x/mod v0.43.0 → v0.44.0"
	for _, failed := range []bool{true, false} {
		got, err := DependencySummary(strings.NewReader(update+"\r# heading"), failed)
		if err != nil || !strings.Contains(got, "    "+update+"\n    # heading") || strings.Contains(got, "diagnostics") != failed {
			t.Fatalf("summary %q, error %v", got, err)
		}
	}
	got, err := DependencySummary(strings.NewReader(""), true)
	if err != nil || !strings.Contains(got, "No report") {
		t.Fatal(got, err)
	}
}

func TestPnpmSummary(t *testing.T) {
	if got := PnpmSummary("private", true); strings.Contains(got, "private") || !strings.Contains(got, "Check the Git diff") {
		t.Fatal(got)
	}
	if got := PnpmSummary("- No changes.", false); !strings.Contains(got, "pnpm-research") || !strings.Contains(got, "- No changes.") {
		t.Fatal(got)
	}
}
