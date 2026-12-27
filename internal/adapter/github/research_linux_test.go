package github

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestResearchJobSummary(t *testing.T) {
	for _, tc := range []struct {
		name     string
		outcomes []string
		want     []string
	}{
		{"pass", []string{"success", "success", "success", "success"}, []string{"All four offline checks passed.", "Action integration | Passed"}},
		{"failure", []string{"success", "failure", "skipped", "skipped"}, []string{"Graph traversal | Passed", "Renovate policy | Failed", "Public summary | Not run", "Open the failed step"}},
		{"setup", []string{"skipped", "skipped", "skipped", "skipped"}, []string{"Check the setup steps"}},
		{"unknown", []string{"cancelled", "private-input", "", "skipped"}, []string{"Cancelled", "Unknown", "Not run"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "summary")
			cmd := exec.Command(diffActionSummary, append([]string{"research"}, tc.outcomes...)...)
			cmd.Env = append(os.Environ(), "GITHUB_STEP_SUMMARY="+path)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			got := readDiffActionFile(t, path, true)
			for _, want := range append(tc.want, "vee-pnpm-experimental") {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in %q", want, got)
				}
			}
			if strings.Contains(got, "private-input") || (tc.name != "pass" && strings.Contains(got, "All four offline checks passed.")) {
				t.Fatal(got)
			}
		})
	}
}
