package github

import (
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

func TestDependencySummaryKeepsCustomMatchLossBesideFinding(t *testing.T) {
	r := report.Report{
		Complete: false,
		Custom: &report.CustomResults{Changes: []report.CustomChange{
			{Path: "a/tools", Name: "runtime", Before: map[string]int{"1": 1}, After: map[string]int{"2": 1}},
			{Path: "b/tools", Name: "runtime", Before: map[string]int{"3": 2}, After: map[string]int{"4": 1}},
			{Path: "c/tools", Name: "runtime", Before: map[string]int{"5": 1}, After: map[string]int{"6": 1}},
		}},
		Diagnostics: []report.Diagnostic{{
			PackageFile: "b/tools",
			Code:        "customManagerIncomplete",
			Message:     `custom manager "runtime": possible match loss`,
			Context:     &report.DiagnosticContext{Check: "custom.regex", CustomName: "runtime", CustomReason: "possible match loss"},
		}},
	}

	text := r.Text()
	summary, err := DependencySummary(strings.NewReader(text), true, &r, "")
	if err != nil {
		t.Fatal(err)
	}
	warning := "        warning: possible match loss"
	if strings.Count(summary, warning) != 1 {
		t.Fatalf("got %d match loss warnings in summary, want one\n%s", strings.Count(summary, warning), summary)
	}
	b := strings.Index(summary, "    b/tools\n")
	warningAt := strings.Index(summary, warning)
	c := strings.Index(summary, "    c/tools\n")
	if b < 0 || warningAt < b || c <= warningAt || !strings.Contains(summary, "        before: \"3\" × 2\n        after: \"4\" × 1\n"+warning) {
		t.Fatalf("warning is not attached to the b/tools finding\n%s", summary)
	}
}
