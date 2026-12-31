package diff

import (
	"maps"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/custommanager"
)

func TestCustomCoverage(t *testing.T) {
	managers, err := custommanager.Compile([]custommanager.Rule{{Name: "tool", CustomType: "regex", FilePattern: "tools", MatchPattern: `v(?P<version>[0-9]+)?`}})
	if err != nil {
		t.Fatal(err)
	}
	inventory := func(s string) Inventory {
		if s == "" {
			return Inventory{}
		}
		return Inventory{"tools": {ID: s, Regular: true}}
	}
	for _, tc := range []struct {
		before, after, issue string
		changed              bool
	}{
		{"", "v1", "", true},
		{"v1", "", "", true},
		{"v1 v2", "v2 v1", "", false},
		{"x", "y", "", false},
		{"v1 v2", "v3", "possible match loss", true},
		{"v1", "x", "possible match loss", true},
		{"v1", "v1 v", "empty or unmatched version capture", false},
		{"v1", "v", "empty or unmatched version capture", false},
		{"v", "v1", "empty or unmatched version capture", false},
	} {
		t.Run(tc.before+"->"+tc.after, func(t *testing.T) {
			got, err := (Options{CustomManagers: managers}).Compare(inventory(tc.before), inventory(tc.after), []string{"tools"}, func(id string) (string, error) { return id, nil })
			if err != nil {
				t.Fatal(err)
			}
			gaps := got.ComparisonIssues["tools"]
			if (len(got.Custom) > 0) != tc.changed || (tc.issue == "" && len(gaps) != 0) || (tc.issue != "" && (len(gaps) != 1 || gaps[0].Message != `custom manager "tool": `+tc.issue)) {
				t.Fatalf("changes %v, gaps %v", got.Custom, gaps)
			}
		})
	}
}

func TestCustomOverflowIsIndependent(t *testing.T) {
	managers, err := custommanager.Compile([]custommanager.Rule{
		{Name: "all", CustomType: "regex", FilePattern: "go.mod", MatchPattern: `(?P<version>x)`},
		{Name: "module", CustomType: "regex", FilePattern: "go.mod", MatchPattern: `require example.org/lib (?P<version>\S+)`},
	})
	if err != nil {
		t.Fatal(err)
	}
	before := Inventory{"go.mod": {ID: "v1.0.0", Regular: true}}
	after := Inventory{"go.mod": {ID: "v1.1.0", Regular: true}}
	for range 2 {
		reads := 0
		got, err := (Options{CustomManagers: managers}).Compare(before, after, []string{"go.mod"}, func(id string) (string, error) {
			reads++
			raw := "module m\nrequire example.org/lib " + id + "\n"
			if id == "v1.1.0" {
				raw += "// " + strings.Repeat("x", 10001) + "\n"
			}
			return raw, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if reads != 2 || len(got.Requirements) != 1 || len(got.Custom) != 1 || got.Custom[0].Name != "module" || !maps.Equal(got.Custom[0].After, map[string]int{"v1.1.0": 1}) || len(got.ComparisonIssues["go.mod"]) != 1 {
			t.Fatalf("reads %d, result %+v", reads, got)
		}
		managers[0], managers[1] = managers[1], managers[0]
	}
}

func TestCustomPreflightCountsSharedBlobOnce(t *testing.T) {
	managers, err := custommanager.Compile([]custommanager.Rule{{
		Name: "tool", CustomType: "regex", FilePattern: "tools", MatchPattern: "v(?P<version>[0-9]+)",
	}})
	if err != nil {
		t.Fatal(err)
	}
	files := Inventory{"tools": {ID: "shared", Regular: true}}
	reads, checks := 0, 0
	plan := Prepare(Options{CustomManagers: managers})
	_, err = plan.CompareWithPreflight(files, files, []string{"tools"}, func(id string) (string, error) {
		reads++
		return "v1", nil
	}, func(ids []string) (bool, error) {
		checks++
		if reads != 0 || len(ids) != 1 || ids[0] != "shared" {
			t.Fatalf("preflight %v after %d reads", ids, reads)
		}
		return true, nil
	})
	if err != nil || checks != 1 || reads != 1 {
		t.Fatalf("checks %d, reads %d, error %v", checks, reads, err)
	}
}
