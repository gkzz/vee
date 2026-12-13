package review

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/evidence"
)

func TestIntroducedWithSharedAndTransitiveAliases(t *testing.T) {
	before := []evidence.Finding{
		{ID: "GO-2026-0001", Aliases: []string{"CVE-2026-1001"}},
		{ID: "provider-duplicate", Aliases: []string{"CVE-2026-1001"}},
	}
	after := []evidence.Finding{
		{ID: "CVE-2026-1001", Aliases: []string{"GHSA-2222-3333-4444"}},
		{ID: "provider-transitive", Aliases: []string{"GHSA-2222-3333-4444"}},
		{ID: "unrelated"},
	}
	for range 2 {
		for range 2 {
			root := advisoryRoots(before, after)
			if advisoryIdentityConflict(root, before, after) {
				t.Fatal("shared aliases were reported as conflicting")
			}
			if got := introduced(root, before, after); len(got) != 1 || got[0].ID != "unrelated" {
				t.Fatalf("introduced = %+v for before=%+v after=%+v", got, before, after)
			}
			if got := introduced(advisoryRoots(after, before), after, before); len(got) != 0 {
				t.Fatalf("introduced after swapping observations = %+v", got)
			}
			slices.Reverse(after)
		}
		slices.Reverse(before)
	}
}

func TestTargetSummaryOnlyListsUnreportedIDs(t *testing.T) {
	change := Change{
		AfterFindings: []evidence.Finding{{ID: "A"}, {ID: "B"}, {ID: "Z"}, {ID: "Z"}, {ID: "C"}},
		Introduced:    []evidence.Finding{{ID: "A", Aliases: []string{"Z"}}},
		StillReported: []evidence.Finding{{ID: "B", Aliases: []string{"C"}}},
	}
	var out bytes.Buffer
	if err := Print(&out, "text", Report{Changes: []Change{change}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Advisories observed at target \"Z\" \"C\"\n") {
		t.Fatal(out.String())
	}
}
