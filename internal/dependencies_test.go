package internal_test

import (
	"os/exec"
	"strings"
	"testing"
)

func TestPackageDependencies(t *testing.T) {
	for _, pkg := range []string{"report", "diff", "compare", "actionrun", "manager", "workflowrefs", "dockerrefs", "custommanager"} {
		t.Run(pkg, func(t *testing.T) {
			// .Deps includes transitive imports but excludes test-only dependencies.
			cmd := exec.Command("go", "list", "-f", `{{join .Deps "\n"}}`, "./"+pkg)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("go list: %v\n%s", err, out)
			}
			for _, dep := range strings.Fields(string(out)) {
				path, ok := strings.CutPrefix(dep, "github.com/gkzz/vee/internal/")
				if !ok {
					continue
				}
				group, _, _ := strings.Cut(path, "/")
				if forbiddenDependency(pkg, group) {
					t.Errorf("%s depends on %s (see ADR 0015)", pkg, dep)
				}
			}
		})
	}
}

func forbiddenDependency(pkg, group string) bool {
	if group == "adapter" {
		return true
	}
	switch pkg {
	case "manager":
		return group != "workflowrefs" && group != "dockerrefs" && group != "custommanager"
	case "workflowrefs", "dockerrefs", "custommanager":
		return group != pkg
	case "actionrun":
		return group != "actionrun"
	case "report":
		return group != "report"
	case "diff":
		return group == "report" || group == "staged"
	case "compare":
		return group == "staged"
	default:
		panic("missing dependency rule for " + pkg)
	}
}

func TestDiffUsesManagerForReferenceChecks(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{join .Imports "\n"}}`, "./diff").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	for _, dep := range strings.Fields(string(out)) {
		switch dep {
		case "github.com/gkzz/vee/internal/workflowrefs", "github.com/gkzz/vee/internal/dockerrefs":
			t.Errorf("diff imports %s directly (see ADR 0026)", dep)
		}
	}
}
