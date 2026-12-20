package report_test

import (
	"os/exec"
	"strings"
	"testing"
)

func TestReportDependencies(t *testing.T) {
	// .Deps includes transitive imports but excludes test-only dependencies.
	cmd := exec.Command("go", "list", "-f", `{{join .Deps "\n"}}`, ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	const internal = "github.com/gkzz/vee/internal/"
	for _, dep := range strings.Fields(string(out)) {
		if strings.HasPrefix(dep, internal) && !strings.HasPrefix(dep, internal+"report/") {
			t.Errorf("report depends on %s (see ADR 0015)", dep)
		}
	}
}
